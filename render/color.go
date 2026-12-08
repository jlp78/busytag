package render

import (
	"fmt"
	"image/color"
	"sort"
	"strconv"
	"strings"
)

// Named colors accepted by ParseColor.
var Colors = map[string]color.RGBA{
	"black":   {0x00, 0x00, 0x00, 0xff},
	"white":   {0xff, 0xff, 0xff, 0xff},
	"red":     {0xc6, 0x28, 0x28, 0xff},
	"darkred": {0x7f, 0x00, 0x00, 0xff},
	"green":   {0x2e, 0x7d, 0x32, 0xff},
	"blue":    {0x15, 0x65, 0xc0, 0xff},
	"navy":    {0x0d, 0x1b, 0x4a, 0xff},
	"yellow":  {0xfb, 0xc0, 0x2d, 0xff},
	"amber":   {0xff, 0xa0, 0x00, 0xff},
	"orange":  {0xef, 0x6c, 0x00, 0xff},
	"purple":  {0x6a, 0x1b, 0x9a, 0xff},
	"indigo":  {0x45, 0x27, 0xa0, 0xff},
	"pink":    {0xc2, 0x18, 0x5b, 0xff},
	"teal":    {0x00, 0x83, 0x8f, 0xff},
	"cyan":    {0x00, 0xbc, 0xd4, 0xff},
	"gray":    {0x61, 0x61, 0x61, 0xff},
	"grey":    {0x61, 0x61, 0x61, 0xff},
	"silver":  {0xbd, 0xbd, 0xbd, 0xff},
}

// ColorNames returns the sorted list of named colors.
func ColorNames() []string {
	var names []string
	for n := range Colors {
		names = append(names, n)
	}
	sort.Strings(names)
	return names
}

// ParseColor accepts a color name, "RRGGBB", "#RRGGBB" or "#RGB".
func ParseColor(s string) (color.RGBA, error) {
	s = strings.ToLower(strings.TrimSpace(s))
	if c, ok := Colors[s]; ok {
		return c, nil
	}
	h := strings.TrimPrefix(s, "#")
	if len(h) == 3 {
		h = string([]byte{h[0], h[0], h[1], h[1], h[2], h[2]})
	}
	if len(h) != 6 {
		return color.RGBA{}, fmt.Errorf("invalid color %q", s)
	}
	v, err := strconv.ParseUint(h, 16, 32)
	if err != nil {
		return color.RGBA{}, fmt.Errorf("invalid color %q", s)
	}
	return color.RGBA{uint8(v >> 16), uint8(v >> 8), uint8(v), 0xff}, nil
}

// Hex formats c as "RRGGBB".
func Hex(c color.Color) string {
	r, g, b, _ := c.RGBA()
	return fmt.Sprintf("%02X%02X%02X", r>>8, g>>8, b>>8)
}

// Vivid scales c so its brightest channel is full intensity, which suits LEDs.
func Vivid(c color.RGBA) color.RGBA {
	m := max(c.R, c.G, c.B)
	if m == 0 {
		return c
	}
	k := 255 / float64(m)
	return color.RGBA{uint8(float64(c.R) * k), uint8(float64(c.G) * k), uint8(float64(c.B) * k), 0xff}
}

// Contrast returns black or white, whichever reads better on c.
func Contrast(c color.Color) color.RGBA {
	r, g, b, _ := c.RGBA()
	lum := 0.299*float64(r>>8) + 0.587*float64(g>>8) + 0.114*float64(b>>8)
	if lum > 150 {
		return Colors["black"]
	}
	return Colors["white"]
}
