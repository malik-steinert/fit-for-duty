package app

import (
	"bytes"
	"image"
	"image/color"
	"image/jpeg"
	"math"
	"math/rand/v2"
	"testing"
)

// modulesOf writes a code as its dark (true) and light modules, from the description of the standard and without
// the tables of the reader, so that a mistake in one of them does not hide in the other.
func modulesOf(code string) []bool {
	left := [10]string{"0001101", "0011001", "0010011", "0111101", "0100011", "0110001", "0101111", "0111011", "0110111", "0001011"}
	parities := [10]string{"LLLLLL", "LLGLGG", "LLGGLG", "LLGGGL", "LGLLGG", "LGGLLG", "LGGGLL", "LGLGLG", "LGLGGL", "LGGLGL"}
	var text string
	add := func(pattern string, mirrored, inverted bool) {
		for i := range pattern {
			bit := pattern[i]
			if mirrored {
				bit = pattern[len(pattern)-1-i]
			}
			if inverted == (bit == '1') {
				text += "0"
			} else {
				text += "1"
			}
		}
	}
	half, parity := len(code)/2, "LLLL"
	digits := code
	if len(code) == 13 {
		parity, digits = parities[code[0]-'0'], code[1:]
	}
	text += "101"
	for i := range half {
		if parity[i] == 'G' { // the second set is the right one read backwards
			add(left[digits[i]-'0'], true, true)
		} else {
			add(left[digits[i]-'0'], false, false)
		}
	}
	text += "01010"
	for i := half; i < 2*half; i++ {
		add(left[digits[i]-'0'], false, true)
	}
	text += "101"
	modules := make([]bool, len(text))
	for i := range text {
		modules[i] = text[i] == '1'
	}
	return modules
}

// shot describes a made-up photo of a code on a package.
type shot struct {
	module  float64 // width of a module in pixels
	turned  float64 // degrees
	blur    int     // pixels
	noise   int     // of 255
	shadow  bool    // the light falls off from one side to the other
	ink     uint8   // how dark the bars are
	paper   uint8
	compact bool    // through a JPEG of middling quality
	slanted float64 // how far the bars lean, as on a package seen from the side: sideways per pixel of height
	strip   float64 // height of the bars in pixels, where they are not as high as printed
}

func (s shot) of(code string) image.Image {
	modules := modulesOf(code)
	if s.module == 0 {
		s.module = 4
	}
	if s.paper == 0 {
		s.paper = 235
	}
	const width, height = 900, 700
	picture := image.NewGray(image.Rect(0, 0, width, height))
	sin, cos := math.Sincos(s.turned * math.Pi / 180)
	codeWidth, codeHeight := float64(len(modules))*s.module, 70*s.module/2
	if s.strip > 0 {
		codeHeight = s.strip
	}
	random := rand.New(rand.NewPCG(1, 2))
	for y := range height {
		for x := range width {
			// where this pixel lies on the package, which is turned around the middle of the picture
			dx, dy := float64(x-width/2), float64(y-height/2)
			u, v := dx*cos+dy*sin+codeWidth/2, -dx*sin+dy*cos+codeHeight/2
			u += (v - codeHeight/2) * s.slanted
			value := float64(150) // the package around the label
			if u > -12*s.module && u < codeWidth+12*s.module && v > -6*s.module && v < codeHeight+6*s.module {
				value = float64(s.paper)
				if u >= 0 && u < codeWidth && v >= 0 && v < codeHeight && modules[int(u/s.module)] {
					value = float64(s.ink)
				}
			}
			if s.shadow {
				value *= 0.45 + 0.55*float64(x)/width
			}
			picture.SetGray(x, y, color.Gray{uint8(value)})
		}
	}
	for range s.blur { // a box, a few times: close to what a lens out of focus does
		blurred := image.NewGray(picture.Rect)
		for y := 1; y < height-1; y++ {
			for x := 1; x < width-1; x++ {
				sum := 0
				for _, d := range [][2]int{{0, 0}, {1, 0}, {-1, 0}, {0, 1}, {0, -1}} {
					sum += int(picture.GrayAt(x+d[0], y+d[1]).Y)
				}
				blurred.SetGray(x, y, color.Gray{uint8(sum / 5)})
			}
		}
		picture = blurred
	}
	if s.noise > 0 {
		for i, value := range picture.Pix {
			picture.Pix[i] = uint8(min(255, max(0, int(value)+random.IntN(2*s.noise+1)-s.noise)))
		}
	}
	if !s.compact {
		return picture
	}
	var file bytes.Buffer
	if err := jpeg.Encode(&file, picture, &jpeg.Options{Quality: 60}); err != nil {
		panic(err)
	}
	decoded, err := jpeg.Decode(&file)
	if err != nil {
		panic(err)
	}
	return decoded
}

func TestBarcodesAreReadFromPhotos(t *testing.T) {
	// One code for every first digit, which decides how the left half is written, plus the short kind.
	codes := []string{"0036000291452", "1234567890128", "2000000000015", "3017620422003", "4006381333931", "5449000000996",
		"6921734976505", "7622210449283", "8000500310427", "9780201379624", "96385074", "40170725"}
	for _, code := range codes {
		if !checkDigitFits(code) {
			t.Fatalf("%s is no code to test with", code)
		}
		picture := shot{}.of(code)
		if got, ok := readBarcode(picture); !ok || got != code {
			t.Errorf("%s straight on: %q %v", code, got, ok)
		}
		// No line reads anything else, such as a short code out of the middle of a long one.
		scanLinesOf(toGray(picture), func(read string, _ int) bool {
			if read != code {
				t.Errorf("a line through %s read %s", code, read)
			}
			return read != code
		})
	}
	for name, s := range map[string]shot{
		"upside down":         {turned: 180},
		"on its side":         {turned: 90},
		"on its other side":   {turned: 270},
		"tilted":              {turned: 9},
		"tilted on its side":  {turned: 97},
		"askew":               {turned: 20},
		"between two lines":   {turned: 22.5},
		"between two others":  {turned: 67.5},
		"across the corner":   {turned: 45},
		"as the box lay":      {turned: 115},
		"nearly upside down":  {turned: 160},
		"small":               {module: 2},
		"large":               {module: 7},
		"out of focus":        {blur: 3},
		"grainy":              {noise: 22},
		"in a shadow":         {shadow: true},
		"pale print":          {ink: 110, paper: 200},
		"light on dark paper": {ink: 20, paper: 120},
		"as a phone sends it": {turned: 5, blur: 1, noise: 8, shadow: true, compact: true},
		"seen from the side":  {slanted: 1.3, module: 2, blur: 1},
	} {
		for _, code := range []string{"3017620422003", "5449000000996", "96385074"} {
			if got, ok := readBarcode(s.of(code)); !ok || got != code {
				t.Errorf("%s, %s: %q %v", code, name, got, ok)
			}
		}
	}
}

func TestWhatIsNoBarcodeIsNotReadAsOne(t *testing.T) {
	random := rand.New(rand.NewPCG(3, 4))
	noise := image.NewGray(image.Rect(0, 0, 900, 700))
	for i := range noise.Pix {
		noise.Pix[i] = uint8(random.IntN(256))
	}
	stripes := image.NewGray(image.Rect(0, 0, 900, 700)) // a fence, a radiator, a striped shirt
	for i := range stripes.Pix {
		if i%900/6%2 == 0 {
			stripes.Pix[i] = 230
		}
	}
	text := image.NewGray(image.Rect(0, 0, 900, 700)) // runs of every width, as print has them
	for y := range 700 {
		dark, left := false, 0
		line := rand.New(rand.NewPCG(uint64(y/9), 5))
		for x := range 900 {
			if left == 0 {
				dark, left = !dark, 2+line.IntN(9)
			}
			left--
			if !dark {
				text.Pix[y*900+x] = 240
			}
		}
	}
	for name, picture := range map[string]image.Image{"noise": noise, "stripes": stripes, "print": text, "nothing": image.NewGray(image.Rect(0, 0, 900, 700)),
		"tiny": image.NewGray(image.Rect(0, 0, 2, 2))} {
		if got, ok := readBarcode(picture); ok {
			t.Errorf("%s was read as %s", name, got)
		}
	}
	// One line alone is not believed, however often it is read: a strip that only one line crosses stays unread,
	// and one high enough for two is read.
	if got, ok := readBarcode(shot{strip: 6}.of("3017620422003")); ok {
		t.Errorf("a strip under a single line was read as %s", got)
	}
	if got, ok := readBarcode(shot{strip: 24}.of("3017620422003")); !ok || got != "3017620422003" {
		t.Errorf("a strip under two lines: %q %v", got, ok)
	}
	// Grain on a plain surface is no bar: the line stays one run.
	grain := make([]float64, 400)
	for i := range grain {
		grain[i] = 200 + float64(random.IntN(20))
	}
	if runs := toRuns(grain); len(runs) != 1 || runs[0] != 400 {
		t.Errorf("grain was taken for %d runs", len(runs))
	}
	// A code with a damaged digit fails its check and is not guessed at.
	damaged := shot{}.of("3017620422003").(*image.Gray)
	for y := range 700 {
		for x := 500; x < 520; x++ {
			damaged.Pix[y*900+x] = 235
		}
	}
	if got, ok := readBarcode(damaged); ok {
		t.Errorf("a damaged code was read as %s", got)
	}
	for code, fits := range map[string]bool{"3017620422003": true, "3017620422004": false, "96385074": true, "96385075": false, "": false, "30176204220o3": false} {
		if checkDigitFits(code) != fits {
			t.Errorf("check digit of %q: want %v", code, fits)
		}
	}
}
