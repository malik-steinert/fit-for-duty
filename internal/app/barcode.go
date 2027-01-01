package app

import (
	"image"
	"image/draw"
	"math"
	"slices"
)

// Reading the barcodes of groceries from a photo: EAN-13, EAN-8 and UPC-A, which is an EAN-13 that begins with 0.
// The way is the usual one for such codes. Many lines are laid through the picture, across and down. Each is turned
// into runs of dark and light, and the runs are compared with the patterns of the digits, in both directions.

// digitRuns are the widths of the four runs of a digit in the left half, light first, in modules. The right half uses
// the same widths beginning with dark, and the second set of the left half ("G") uses them backwards.
var digitRuns = [10][4]int{{3, 2, 1, 1}, {2, 2, 2, 1}, {2, 1, 2, 2}, {1, 4, 1, 1}, {1, 1, 3, 2}, {1, 2, 3, 1}, {1, 1, 1, 4}, {1, 3, 1, 2}, {1, 2, 1, 3}, {3, 1, 1, 2}}

// firstDigit is told by which of the six left digits use the second set: bit 5 is the first of them.
var firstDigit = [10]int{0b000000, 0b001011, 0b001101, 0b001110, 0b010011, 0b011001, 0b011100, 0b010101, 0b010110, 0b011010}

// scanAngles are the directions the lines run in, the likely ones first. A line reads a code that is turned up to
// about 15 degrees against it, so these leave no gap.
var scanAngles = []float64{0, 90, 45, 135, 22.5, 67.5, 112.5, 157.5}

const (
	scanLines  = 120 // through the picture in each direction
	sampleStep = 0.5 // along a line, in pixels
	// quietRoom is the light room a code needs on both sides, in modules. Inside a code no light run is wider than
	// four, so nothing that begins or ends in the middle of one passes for a code of its own.
	quietRoom   = 5.0
	worstRun    = 0.7  // how far one run may be off, in modules
	worstDigit  = 0.45 // how far the runs of a digit or a guard may be off on average, in modules
	leastSpread = 28.0 // between light and dark, of 255: less is a plain surface
)

// readBarcode returns the digits of the code in the picture. A code counts once two lines agree on it, because a
// single line through print or a pattern can look like one by chance.
func readBarcode(picture image.Image) (code string, ok bool) {
	seen := map[string]int{} // the line that read a code first
	scanLinesOf(toGray(picture), func(read string, line int) bool {
		first, before := seen[read]
		if !before {
			seen[read] = line
		}
		code, ok = read, before && first != line
		return ok
	})
	if !ok {
		code = ""
	}
	return code, ok
}

// scanLinesOf lays the lines through a picture and reports every code one of them reads, until found says enough.
// Each line has a number, and is read twice.
func scanLinesOf(gray *image.Gray, found func(code string, line int) bool) {
	width, height := float64(gray.Rect.Dx()), float64(gray.Rect.Dy())
	reach := math.Hypot(width, height) / 2
	line := make([]float64, 0, int(2*reach/sampleStep)+1)
	// First with the neighbours to both sides of the line mixed in, which calms grain. Then without, for bars that
	// stand askew to the line, as on a package photographed from the side: there the neighbours blur.
	for _, mixed := range []float64{1, 0} {
		for direction, degrees := range scanAngles {
			sin, cos := math.Sincos(degrees * math.Pi / 180)
			for n := range scanLines {
				// from the middle outwards: that is where people put what they photograph
				shift := float64((n+1)/2*(1-2*(n%2))) * 2 * reach / (scanLines + 2)
				line = line[:0]
				for along := -reach; along <= reach; along += sampleStep {
					x, y := width/2+along*cos-shift*sin, height/2+along*sin+shift*cos
					if x < 1 || y < 1 || x >= width-2 || y >= height-2 {
						continue
					}
					value := brightness(gray, x, y)
					if mixed > 0 {
						value = (value + brightness(gray, x-sin, y+cos) + brightness(gray, x+sin, y-cos)) / 3
					}
					line = append(line, value)
				}
				if len(line) < 120 { // shorter than the narrowest code
					continue
				}
				runs := toRuns(line)
				for range 2 {
					for _, code := range codesIn(runs) {
						if found(code, direction*scanLines+n) {
							return
						}
					}
					slices.Reverse(runs)
				}
			}
		}
	}
}

// brightness of a place between pixels, mixed from the four around it.
func brightness(gray *image.Gray, x, y float64) float64 {
	left, top := int(x), int(y)
	fx, fy := x-float64(left), y-float64(top)
	at := top*gray.Stride + left
	upper := float64(gray.Pix[at])*(1-fx) + float64(gray.Pix[at+1])*fx
	lower := float64(gray.Pix[at+gray.Stride])*(1-fx) + float64(gray.Pix[at+gray.Stride+1])*fx
	return upper*(1-fy) + lower*fy
}

func toGray(picture image.Image) *image.Gray {
	switch p := picture.(type) {
	case *image.Gray:
		return p
	case *image.YCbCr: // what a JPEG decodes to: its first plane is the brightness
		bounds := p.Bounds()
		gray := image.NewGray(image.Rect(0, 0, bounds.Dx(), bounds.Dy()))
		for y := range bounds.Dy() {
			from := p.YOffset(bounds.Min.X, bounds.Min.Y+y)
			copy(gray.Pix[y*gray.Stride:y*gray.Stride+bounds.Dx()], p.Y[from:from+bounds.Dx()])
		}
		return gray
	}
	bounds := picture.Bounds()
	gray := image.NewGray(image.Rect(0, 0, bounds.Dx(), bounds.Dy()))
	draw.Draw(gray, gray.Rect, picture, bounds.Min, draw.Src)
	return gray
}

// toRuns turns the brightness along a line into the lengths of its runs, light and dark in turn, light first.
// What is dark is decided against the surroundings, so that a shadow across the code does not swallow half of it.
// A run ends where the brightness crosses the middle between two samples, not at a sample: narrow bars are only a
// few samples wide, and whole samples would be too coarse for them.
func toRuns(line []float64) []float64 {
	reach := max(len(line)/12, 16) // wider than the widest bar, narrower than a shadow
	lows, highs := extremes(line, reach, false), extremes(line, reach, true)
	runs := make([]float64, 0, 256)
	dark, began := false, 0.0
	before := 0.0 // how far the last sample was above the middle
	for i, value := range line {
		above := value - (highs[i]+lows[i])/2
		isDark := highs[i]-lows[i] >= leastSpread && above < 0
		if isDark != dark {
			edge := float64(i)
			if i > 0 && before != above && (before < 0) != (above < 0) {
				edge = float64(i) - 1 + before/(before-above)
			}
			runs = append(runs, edge-began)
			dark, began = isDark, edge
		}
		before = above
	}
	return append(runs, float64(len(line))-began)
}

// extremes returns for every place the lowest or the highest value within reach of it.
func extremes(line []float64, reach int, highest bool) []float64 {
	result := make([]float64, len(line))
	queue := make([]int, 0, len(line)) // places whose values rise (or fall) towards the newest
	beats := func(a, b float64) bool { return a <= b != highest || a == b }
	next := 0
	for i := range line {
		for ; next < len(line) && next <= i+reach; next++ {
			for len(queue) > 0 && beats(line[next], line[queue[len(queue)-1]]) {
				queue = queue[:len(queue)-1]
			}
			queue = append(queue, next)
		}
		if queue[0] < i-reach {
			queue = queue[1:]
		}
		result[i] = line[queue[0]]
	}
	return result
}

// off says how far runs are from a pattern on average, in modules; the pattern is stretched to their length.
// Anything above worstDigit is no match, and so is a single run that is far off.
func off(runs []float64, pattern []int) float64 {
	length, modules := 0.0, 0
	for i := range pattern {
		length += runs[i]
		modules += pattern[i]
	}
	if length < float64(modules) {
		return 9
	}
	module := length / float64(modules)
	total := 0.0
	for i := range pattern {
		miss := runs[i]/module - float64(pattern[i])
		if miss < 0 {
			miss = -miss
		}
		if miss > worstRun {
			return 9
		}
		total += miss
	}
	return total / float64(len(pattern))
}

var (
	sideGuard   = []int{1, 1, 1}
	middleGuard = []int{1, 1, 1, 1, 1}
)

// digitAt reads the digit whose four runs begin at a place. second says whether it came from the second set.
func digitAt(runs []float64, at int, sets int) (digit int, second, ok bool) {
	best := worstDigit
	for candidate, pattern := range digitRuns {
		if miss := off(runs[at:], pattern[:]); miss < best {
			best, digit, second, ok = miss, candidate, false, true
		}
		if sets == 2 {
			backwards := []int{pattern[3], pattern[2], pattern[1], pattern[0]}
			if miss := off(runs[at:], backwards); miss < best {
				best, digit, second, ok = miss, candidate, true, true
			}
		}
	}
	return digit, second, ok
}

// codesIn finds what reads as a code along one line, from left to right.
func codesIn(runs []float64) []string {
	var found []string
	for start := 1; start+3 < len(runs); start += 2 { // dark runs stand at the odd places
		guard := runs[start] + runs[start+1] + runs[start+2]
		if runs[start-1] < quietRoom*guard/3 || off(runs[start:], sideGuard) > worstDigit {
			continue
		}
		for _, half := range []int{6, 4} {
			if code, ok := codeAt(runs, start+3, half); ok {
				found = append(found, code)
				break
			}
		}
	}
	return found
}

// codeAt reads a code with so many digits per half, beginning after its left guard.
func codeAt(runs []float64, at, half int) (string, bool) {
	if at+half*8+5+3+1 > len(runs) { // the digits, both guards, and the light room after them
		return "", false
	}
	digits := make([]byte, 0, 13)
	parity := 0
	sets := 1
	if half == 6 {
		sets = 2
	}
	for range half {
		digit, second, ok := digitAt(runs, at, sets)
		if !ok {
			return "", false
		}
		parity <<= 1
		if second {
			parity |= 1
		}
		digits = append(digits, byte('0'+digit))
		at += 4
	}
	if half == 6 {
		first := -1
		for digit, pattern := range firstDigit {
			if pattern == parity {
				first = digit
			}
		}
		if first < 0 {
			return "", false
		}
		digits = append([]byte{byte('0' + first)}, digits...)
	}
	if off(runs[at:], middleGuard) > worstDigit {
		return "", false
	}
	at += 5
	for range half { // the right half has the widths of the first set, beginning with dark
		digit, _, ok := digitAt(runs, at, 1)
		if !ok {
			return "", false
		}
		digits = append(digits, byte('0'+digit))
		at += 4
	}
	if off(runs[at:], sideGuard) > worstDigit || !checkDigitFits(string(digits)) {
		return "", false
	}
	if guard := runs[at] + runs[at+1] + runs[at+2]; runs[at+3] < quietRoom*guard/3 {
		return "", false
	}
	return string(digits), true
}

// checkDigitFits tests the last digit of a code: counted from the right, every second digit weighs three.
func checkDigitFits(code string) bool {
	sum := 0
	for i := range len(code) {
		digit := int(code[len(code)-1-i] - '0')
		if digit < 0 || digit > 9 {
			return false
		}
		if i%2 == 1 {
			digit *= 3
		}
		sum += digit
	}
	return len(code) > 0 && sum%10 == 0
}
