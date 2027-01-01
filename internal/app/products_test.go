package app

import (
	"bytes"
	"image/jpeg"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
)

// A stand-in for Open Food Facts with a handful of products, as that service writes them.
const (
	nutellaFacts = `{"code":"3017620422003","status":1,"product":{"product_name":"Nutella","product_name_de":"Nutella Nuss-Nugat-Creme","brands":"Ferrero, Nutella",
		"product_quantity":400,"product_quantity_unit":"g","serving_quantity":"15","serving_quantity_unit":"g","nutrition_data_per":"100g",
		"nutriments":{"energy-kcal_100g":539,"energy_100g":2252,"proteins_100g":6.3,"carbohydrates_100g":57.5,"sugars_100g":"56.3","fat_100g":30.9,"salt_100g":0.107}}}`
	colaFacts = `{"code":"5449000000996","status":1,"product":{"product_name":"Coca-Cola Original","brands":"Coca-Cola","product_quantity":"330","product_quantity_unit":"ml",
		"nutrition_data_per":"100ml","nutriments":{"energy_100g":180,"proteins_100g":0,"carbohydrates_100g":10.6,"sugars_100g":10.6,"fat_100g":0,"caffeine_100g":0.0096}}}`
	// What people enter there is not always sound: a nameless product, impossible values, a text for a number.
	oddFacts = `{"code":"4006381333931","status":1,"product":{"product_name":"  ","generic_name":"Stift","brands":"","product_quantity":0,
		"nutriments":{"energy-kcal_100g":-5,"proteins_100g":140,"carbohydrates_100g":"viel","fat_100g":12}}}`
)

type foodFacts struct {
	*httptest.Server
	asked  atomic.Int32
	last   atomic.Value // the last request line
	agent  atomic.Value
	broken atomic.Bool
}

func newFoodFacts(t *testing.T) *foodFacts {
	facts := &foodFacts{}
	facts.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		facts.asked.Add(1)
		facts.last.Store(r.URL.RequestURI())
		facts.agent.Store(r.UserAgent())
		code := strings.TrimPrefix(r.URL.Path, "/api/v2/product/")
		// As the real service does: the size of the package is only in an answer that asks for its text as well.
		write := func(product string) {
			if !slices.Contains(strings.Split(r.URL.Query().Get("fields"), ","), "quantity") {
				product = strings.ReplaceAll(product, `"product_quantity":`, `"left_out":`)
			}
			w.Write([]byte(product))
		}
		switch {
		case facts.broken.Load():
			w.WriteHeader(http.StatusServiceUnavailable) // and says so the way it says everything
			w.Write([]byte(`{"status":0,"status_verbose":"down for maintenance"}`))
		case code == "3017620422003":
			write(nutellaFacts)
		case code == "5449000000996":
			write(colaFacts)
		case code == "4006381333931":
			write(oddFacts)
		case code == "0036000291452":
			http.Redirect(w, r, "/api/v2/product/3017620422003", http.StatusFound)
		case code == "96385074":
			w.Write([]byte(`{"code":"96385074","status":0,"status_verbose":"product not found"}`))
		default:
			w.WriteHeader(http.StatusNotFound)
			w.Write([]byte(`{"code":"` + code + `","status":0}`))
		}
	}))
	t.Cleanup(facts.Close)
	return facts
}

// withProducts runs a server that looks products up at the given address.
func withProducts(t *testing.T, address string) client {
	t.Helper()
	proxy := Auth{TrustedProxies: []netip.Prefix{netip.MustParsePrefix("127.0.0.1/32")}}
	store := openTestStore(t)
	if err := proxy.prepare(store); err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(NewApp(store, proxy, AISettings{}, nil, ProductSettings{BaseURL: address}))
	t.Cleanup(server.Close)
	return client{t, server.URL, "morgan"}
}

// lookUp sends a code, or the photo of one, the way the interface does.
func (c client) lookUp(fields map[string]string, photo []byte, wantStatus int, out any) {
	c.t.Helper()
	var pictures [][]byte
	if photo != nil {
		pictures = [][]byte{photo}
	}
	c.upload("/api/products", pictures, fields, wantStatus, out)
}

func photoOf(t *testing.T, code string) []byte {
	var file bytes.Buffer
	if err := jpeg.Encode(&file, shot{turned: 4, blur: 1}.of(code), &jpeg.Options{Quality: 80}); err != nil {
		t.Fatal(err)
	}
	return file.Bytes()
}

func TestAProductIsLookedUpByTheNumberOfItsBarcode(t *testing.T) {
	facts := newFoodFacts(t)
	c := withProducts(t, facts.URL)

	var got struct {
		Code    string
		Product *Product
	}
	c.lookUp(map[string]string{"code": "3017620422003", "language": "de"}, nil, 200, &got)
	p := got.Product
	if got.Code != "3017620422003" || p == nil || p.Name != "Nutella Nuss-Nugat-Creme (Ferrero)" || p.Unit != "g" ||
		!near(p.Kcal, 539) || !near(p.Protein, 6.3) || !near(p.Carbs, 57.5) || !near(p.Sugar, 56.3) || !near(p.Fat, 30.9) || p.Caffeine != nil ||
		!near(p.Serving, 15) || !near(p.Package, 400) {
		t.Fatalf("nutella: %+v", p)
	}
	// Only what the answer needs is asked for, in the language of the reader, and the service learns which program asks.
	asked := facts.last.Load().(string)
	if !strings.HasPrefix(asked, "/api/v2/product/3017620422003?") || !strings.Contains(asked, "lc=de") || !strings.Contains(asked, "product_name_de") ||
		!strings.Contains(asked, "fields=") || !strings.HasPrefix(facts.agent.Load().(string), "FitForDuty") {
		t.Fatalf("asked %s as %s", asked, facts.agent.Load())
	}

	// A drink: millilitres, energy only in kilojoules, caffeine in grams. No serving is known.
	c.lookUp(map[string]string{"code": " 5449000 000996 "}, nil, 200, &got)
	p = got.Product
	if p.Name != "Coca-Cola Original" || p.Unit != "ml" || !near(p.Kcal, 180/4.184) || !near(p.Caffeine, 9.6) || p.Serving != nil || !near(p.Package, 330) {
		t.Fatalf("cola: %+v", p)
	}
	if asked := facts.last.Load().(string); !strings.Contains(asked, "lc=en") {
		t.Fatalf("without a language English is asked for: %s", asked)
	}

	// What is impossible there is unknown here, and unknown is not zero.
	c.lookUp(map[string]string{"code": "4006381333931"}, nil, 200, &got)
	p = got.Product
	if p.Name != "Stift" || p.Kcal != nil || p.Protein != nil || p.Carbs != nil || !near(p.Fat, 12) || p.Package != nil || p.Unit != "g" {
		t.Fatalf("odd product: %+v", p)
	}

	// The twelve digits of an American code are the same product as thirteen with a zero in front.
	before := facts.asked.Load()
	var unknown struct {
		Code    string
		Product *Product
	}
	unknown.Product = &Product{}
	c.lookUp(map[string]string{"code": "012345678905"}, nil, 200, &unknown)
	if unknown.Code != "0012345678905" || unknown.Product != nil || facts.asked.Load() != before+1 {
		t.Fatalf("unknown product: %+v", unknown)
	}
	unknown.Product = &Product{}
	c.lookUp(map[string]string{"code": "96385074"}, nil, 200, &unknown) // unknown, said with status 200
	if unknown.Code != "96385074" || unknown.Product != nil {
		t.Fatalf("unknown short code: %+v", unknown)
	}
}

func TestWhatIsNoBarcodeNumberNeverReachesTheService(t *testing.T) {
	facts := newFoodFacts(t)
	c := withProducts(t, facts.URL)
	var refused struct{ Code string }
	for _, code := range []string{"3017620422004", "301762042200", "30176204220031", "abc", "3017620422003/../../search", "٣٠١٧٦٢٠٤٢٢٠٠٣"} {
		c.lookUp(map[string]string{"code": code}, nil, 400, &refused)
		if refused.Code != "barcode_invalid" {
			t.Fatalf("%q: %+v", code, refused)
		}
	}
	c.lookUp(map[string]string{}, nil, 400, &refused)
	c.lookUp(map[string]string{}, []byte("no picture"), 400, nil)
	if facts.asked.Load() != 0 {
		t.Fatalf("the service was asked %d times", facts.asked.Load())
	}
}

func TestTheBarcodeIsReadFromAPhotoOnThisServer(t *testing.T) {
	facts := newFoodFacts(t)
	c := withProducts(t, facts.URL)
	var got struct {
		Code    string
		Product *Product
	}
	c.lookUp(map[string]string{"language": "de"}, photoOf(t, "3017620422003"), 200, &got)
	if got.Code != "3017620422003" || got.Product == nil || got.Product.Name != "Nutella Nuss-Nugat-Creme (Ferrero)" {
		t.Fatalf("photo of nutella: %+v %+v", got, got.Product)
	}
	// A photo without a code is refused with its own word, and nobody is asked about it.
	before := facts.asked.Load()
	var blank bytes.Buffer
	jpeg.Encode(&blank, shot{ink: 235}.of("3017620422003"), nil) // bars as light as the paper
	var refused struct{ Code string }
	c.lookUp(map[string]string{}, blank.Bytes(), 422, &refused)
	if refused.Code != "barcode_unreadable" || facts.asked.Load() != before {
		t.Fatalf("blank photo: %+v, asked %d", refused, facts.asked.Load()-before)
	}
	// A photo comes before a number typed along with it: the number may be left from an earlier try.
	c.lookUp(map[string]string{"code": "5449000000996"}, photoOf(t, "3017620422003"), 200, &got)
	if got.Code != "3017620422003" {
		t.Fatalf("photo and number: %+v", got)
	}
}

func TestATroubledServiceIsSaidSoAndNotFollowedElsewhere(t *testing.T) {
	facts := newFoodFacts(t)
	c := withProducts(t, facts.URL)
	var refused struct{ Code string }
	c.lookUp(map[string]string{"code": "0036000291452"}, nil, 502, &refused) // answers with a redirect
	if refused.Code != "products_unreachable" || facts.asked.Load() != 1 {
		t.Fatalf("redirect: %+v after %d requests", refused, facts.asked.Load())
	}
	facts.broken.Store(true)
	c.lookUp(map[string]string{"code": "3017620422003"}, nil, 502, &refused)
	facts.Close()
	c.lookUp(map[string]string{"code": "3017620422003"}, nil, 502, &refused)
	if refused.Code != "products_unreachable" {
		t.Fatalf("service down: %+v", refused)
	}
}

func TestWithoutAProductDatabaseNothingOffersOne(t *testing.T) {
	var session struct{ Products bool }
	off := newClient(t)
	off.do("GET", "/api/session", "", 200, &session)
	var refused struct{ Code string }
	off.lookUp(map[string]string{"code": "3017620422003"}, nil, 404, &refused)
	if session.Products || refused.Code != "products_off" {
		t.Fatalf("off: session %+v, refusal %+v", session, refused)
	}
	on := withProducts(t, "https://products.example")
	on.do("GET", "/api/session", "", 200, &session)
	if !session.Products {
		t.Fatal("the session does not say that products can be looked up")
	}
	// Nobody looks anything up without being signed in.
	on.user = ""
	on.lookUp(map[string]string{"code": "3017620422003"}, nil, 401, nil)
}

func TestTheProductDatabaseComesFromTheEnvironment(t *testing.T) {
	for value, want := range map[string]string{"": "https://world.openfoodfacts.org", "off": "", "OFF": "", "https://off.example/": "https://off.example",
		"http://127.0.0.1:8090": "http://127.0.0.1:8090"} {
		got, err := productsFromEnv(value)
		if err != nil || got.BaseURL != want {
			t.Errorf("%q: %+v %v, want %q", value, got, err, want)
		}
	}
	for _, value := range []string{"world.openfoodfacts.org", "ftp://off.example", "https://user:secret@off.example", "https://off.example/?key=1", "on"} {
		if got, err := productsFromEnv(value); err == nil {
			t.Errorf("%q was accepted as %+v", value, got)
		} else if strings.Contains(err.Error(), "secret") {
			t.Errorf("the refusal repeats the value: %v", err)
		}
	}
}
