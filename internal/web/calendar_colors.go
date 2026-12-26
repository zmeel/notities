package web

import (
	"math"
	"strconv"
	"strings"
)

// calendarHues are the hues, in degrees, of the classes calendar-0 and up in
// the style sheet: blue, red, green, orange, purple, teal, pink and yellow.
var calendarHues = [...]float64{220, 2, 135, 25, 270, 185, 325, 48}

// nearestColor returns the number of the class that looks most like a colour
// such as "#2f5bd3" or "#2F5BD3FF", of those not used yet. Without a colour,
// or for a grey one, it is the first that is free.
func nearestColor(color string, used map[int]bool) int {
	hue, ok := hueOf(color)
	best, distance := 0, math.Inf(1)
	for i, candidate := range calendarHues {
		if used[i] {
			continue
		}
		away := math.Abs(candidate - hue)
		away = min(away, 360-away)
		if !ok {
			away = float64(i)
		}
		if away < distance {
			best, distance = i, away
		}
	}
	return best
}

// hueOf returns where a colour is on the colour wheel. The bool is false for
// a text that is not a colour, and for grey.
func hueOf(color string) (float64, bool) {
	digits := strings.TrimPrefix(strings.TrimSpace(color), "#")
	if len(digits) != 6 && len(digits) != 8 {
		return 0, false
	}
	number, err := strconv.ParseUint(digits[:6], 16, 32)
	if err != nil {
		return 0, false
	}
	r, g, b := float64(number>>16), float64(number>>8&0xff), float64(number&0xff)
	spread := max(r, g, b) - min(r, g, b)
	return angle(r, g, b, spread), spread >= 20
}

// angle works out the hue in degrees; spread is how far the parts are apart.
func angle(r, g, b, spread float64) float64 {
	switch max(r, g, b) {
	case min(r, g, b):
		return 0
	case r:
		return math.Mod((g-b)/spread+6, 6) * 60
	case g:
		return ((b-r)/spread + 2) * 60
	}
	return ((r-g)/spread + 4) * 60
}
