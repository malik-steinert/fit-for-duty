package app

import (
	"context"
	"encoding/json"
	"errors"
	"image"
	"io"
	"log"
	"math"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// ProductSettings name the database that knows packaged food by its barcode: Open Food Facts, or anything that
// answers like it. Without an address nothing is looked up, and nothing in the interface offers to.
type ProductSettings struct {
	BaseURL string
}

const (
	openFoodFacts   = "https://world.openfoodfacts.org"
	productsTimeout = 10 * time.Second
	maxProductBytes = 1 << 20
	// Open Food Facts asks every program to say what it is.
	productsAgent = "FitForDuty/1 (self-hosted food diary)"
	// Only these are asked for; a product there has hundreds of fields.
	// quantity and serving_size are the texts the two numbers are worked out from; the service leaves the numbers out
	// of an answer that does not ask for the texts too.
	productFields = "code,product_name,generic_name,brands,quantity,product_quantity,product_quantity_unit,serving_size,serving_quantity,serving_quantity_unit,nutrition_data_per,nutriments"
)

// productsFromEnv reads FFD_PRODUCTS_URL. Unset means Open Food Facts, "off" means no lookups.
func productsFromEnv(value string) (ProductSettings, error) {
	switch {
	case value == "":
		return ProductSettings{BaseURL: openFoodFacts}, nil
	case strings.EqualFold(value, "off"):
		return ProductSettings{}, nil
	}
	address, err := url.Parse(value)
	if err != nil || (address.Scheme != "https" && address.Scheme != "http") || address.Host == "" || address.User != nil || address.RawQuery != "" || address.Fragment != "" {
		return ProductSettings{}, errors.New(`FFD_PRODUCTS_URL must be "off" or an address like https://host, without user name and parameters`)
	}
	return ProductSettings{BaseURL: strings.TrimRight(value, "/")}, nil
}

var productsClient = &http.Client{
	Timeout: productsTimeout,
	// The address is the one the operator chose; an answer must not send the server elsewhere.
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
}

// Product is what the label says, per 100 g or 100 ml. What the database does not know, or knows impossibly, is nil.
type Product struct {
	Name     string   `json:"name"`
	Unit     string   `json:"unit"` // g or ml
	Kcal     *float64 `json:"kcal"`
	Protein  *float64 `json:"protein"`
	Carbs    *float64 `json:"carbs"`
	Sugar    *float64 `json:"sugar"`
	Fat      *float64 `json:"fat"`
	Caffeine *float64 `json:"caffeine"` // mg
	Serving  *float64 `json:"serving"`  // the size of one, in the unit
	Package  *float64 `json:"package"`  // what the whole package holds
}

var (
	errProductsOff         = refusal{http.StatusNotFound, "products_off"}
	errBarcodeInvalid      = refusal{http.StatusBadRequest, "barcode_invalid"}
	errBarcodeUnreadable   = refusal{http.StatusUnprocessableEntity, "barcode_unreadable"}
	errProductsUnreachable = refusal{http.StatusBadGateway, "products_unreachable"}
)

// postProduct answers with the number of a barcode and the product it stands for, or nil where the database has
// none. The number is typed, or read from a photo. The photo is read here and goes nowhere; only the number does.
func (a *App) postProduct(_ string, r *http.Request) (int, any, error) {
	if a.products.BaseURL == "" {
		return 0, nil, errProductsOff
	}
	if err := r.ParseMultipartForm(maxPhotoBytes); err != nil {
		return 0, nil, badRequest("the photo is too large or the form is broken")
	}
	code, err := barcodeOf(r)
	if err != nil {
		return 0, nil, err
	}
	product, err := a.products.find(r.Context(), code, spokenIn(r))
	if err != nil {
		return 0, nil, err
	}
	return http.StatusOK, map[string]any{"code": code, "product": product}, nil
}

// barcodeOf takes the number from the photo if there is one, else from what was typed.
func barcodeOf(r *http.Request) (string, error) {
	if files := r.MultipartForm.File["photo"]; len(files) > 0 {
		file, err := files[0].Open()
		if err != nil {
			return "", err
		}
		defer file.Close()
		picture, err := decodePhoto(file)
		if err != nil {
			return "", err
		}
		code, ok := readBarcode(picture)
		if !ok {
			return "", errBarcodeUnreadable
		}
		return code, nil
	}
	code := strings.ReplaceAll(r.FormValue("code"), " ", "") // people type the groups as they are printed
	for _, digit := range []byte(code) {
		if digit < '0' || digit > '9' {
			return "", errBarcodeInvalid
		}
	}
	if (len(code) != 8 && len(code) != 12 && len(code) != 13) || !checkDigitFits(code) {
		return "", errBarcodeInvalid
	}
	if len(code) == 12 { // the American kind is the long one with a zero in front
		code = "0" + code
	}
	return code, nil
}

// find asks the database for a product. The code holds digits only, so it cannot lead the request astray.
func (s ProductSettings) find(ctx context.Context, code, language string) (*Product, error) {
	query := url.Values{"lc": {language}, "fields": {productFields + ",product_name_" + language + ",generic_name_" + language}}
	request, err := http.NewRequestWithContext(ctx, "GET", s.BaseURL+"/api/v2/product/"+code+"?"+query.Encode(), nil)
	if err != nil {
		return nil, err
	}
	request.Header.Set("User-Agent", productsAgent)
	request.Header.Set("Accept", "application/json")
	response, err := productsClient.Do(request)
	if err != nil {
		log.Printf("product database: %v", errors.Unwrap(err)) // without the address: it carries the code
		return nil, errProductsUnreachable
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK && response.StatusCode != http.StatusNotFound {
		log.Printf("product database: status %d", response.StatusCode)
		return nil, errProductsUnreachable
	}
	var answer struct {
		Product map[string]json.RawMessage `json:"product"` // missing where the code is unknown, whatever the status
	}
	if err := json.NewDecoder(io.LimitReader(response.Body, maxProductBytes)).Decode(&answer); err != nil {
		if response.StatusCode == http.StatusNotFound {
			return nil, nil
		}
		log.Printf("product database: unreadable answer")
		return nil, errProductsUnreachable
	}
	if response.StatusCode == http.StatusNotFound || answer.Product == nil {
		return nil, nil
	}
	return readProduct(answer.Product, language), nil
}

// readProduct takes from an entry of the database what a diary entry needs. Anyone can write there, so nothing is
// taken on trust: a number may come as text, and a value no food can have counts as unknown.
func readProduct(fields map[string]json.RawMessage, language string) *Product {
	text := func(names ...string) string {
		for _, name := range names {
			var value string
			if json.Unmarshal(fields[name], &value) == nil {
				if value = clean(value); value != "" {
					return value
				}
			}
		}
		return ""
	}
	var nutriments map[string]json.RawMessage
	_ = json.Unmarshal(fields["nutriments"], &nutriments) // without them the product still has a name
	per100 := func(name string, most float64) *float64 { return sane(number(nutriments[name+"_100g"]), 0, most) }

	p := &Product{Unit: "g"}
	if text("nutrition_data_per") == "100ml" || text("product_quantity_unit") == "ml" || text("serving_quantity_unit") == "ml" {
		p.Unit = "ml"
	}
	p.Name = text("product_name_"+language, "product_name", "generic_name_"+language, "generic_name")
	brand, _, _ := strings.Cut(text("brands"), ",")
	switch brand = strings.TrimSpace(brand); {
	case p.Name == "":
		p.Name = brand
	case brand != "" && !strings.Contains(strings.ToLower(p.Name), strings.ToLower(brand)):
		p.Name += " (" + brand + ")"
	}
	if utf8.RuneCountInString(p.Name) > maxEntryName {
		p.Name = string([]rune(p.Name)[:maxEntryName])
	}
	p.Kcal = per100("energy-kcal", 1000)
	if p.Kcal == nil { // some labels give kilojoules only
		if joules := per100("energy", 4200); joules != nil {
			kcal := *joules / 4.184
			p.Kcal = &kcal
		}
	}
	p.Protein, p.Carbs, p.Sugar, p.Fat = per100("proteins", 100), per100("carbohydrates", 100), per100("sugars", 100), per100("fat", 100)
	if grams := per100("caffeine", 5); grams != nil { // kept there in grams
		mg := *grams * 1000
		p.Caffeine = &mg
	}
	p.Serving = sane(number(fields["serving_quantity"]), 0.1, 20000)
	p.Package = sane(number(fields["product_quantity"]), 0.1, 20000)
	return p
}

// number reads a JSON number, or a text that holds one.
func number(raw json.RawMessage) *float64 {
	var value float64
	if json.Unmarshal(raw, &value) != nil {
		var text string
		if json.Unmarshal(raw, &text) != nil {
			return nil
		}
		parsed, err := strconv.ParseFloat(strings.TrimSpace(text), 64)
		if err != nil {
			return nil
		}
		value = parsed
	}
	if raw == nil || math.IsNaN(value) || math.IsInf(value, 0) {
		return nil
	}
	return &value
}

// sane returns the value if a food can have it.
func sane(value *float64, least, most float64) *float64 {
	if value == nil || *value < least || *value > most {
		return nil
	}
	return value
}

// clean keeps what can be shown in one line.
func clean(text string) string {
	return strings.Join(strings.FieldsFunc(text, func(r rune) bool { return unicode.IsSpace(r) || unicode.IsControl(r) }), " ")
}

// decodePhoto reads a picture of a size that is safe to unpack.
func decodePhoto(file io.ReadSeeker) (image.Image, error) {
	unreadable := badRequest("the photo must be a JPEG or PNG")
	size, _, err := image.DecodeConfig(file)
	if err != nil || size.Width*size.Height > maxPhotoPixels {
		return nil, unreadable
	}
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		return nil, err
	}
	picture, _, err := image.Decode(file)
	if err != nil {
		return nil, unreadable
	}
	return picture, nil
}
