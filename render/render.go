// Package render draws text status images sized for the Busy Tag display.
package render

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"math"
	"strings"

	xdraw "golang.org/x/image/draw"
	"golang.org/x/image/font"
	"golang.org/x/image/font/gofont/gobold"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"
)

// Options control how a status image is drawn. Zero values get defaults.
type Options struct {
	Width, Height int         // default 240x280
	Background    color.Color // default black
	Foreground    color.Color // default: black or white for contrast
	Subtitle      string      // smaller text along the bottom
	Border        bool        // draw a frame in the foreground color
	Padding       int         // default 10
	MaxFontSize   float64     // default 96
	FontData      []byte      // TTF/OTF; default Go Bold
}

func (o *Options) defaults() {
	if o.Width == 0 {
		o.Width = 240
	}
	if o.Height == 0 {
		o.Height = 280
	}
	if o.Background == nil {
		o.Background = color.Black
	}
	if o.Foreground == nil {
		o.Foreground = Contrast(o.Background)
	}
	if o.Padding == 0 {
		o.Padding = 10
	}
	if o.MaxFontSize == 0 {
		o.MaxFontSize = 96
	}
	if o.FontData == nil {
		o.FontData = gobold.TTF
	}
}

// Text renders title, auto-sized and word-wrapped to fill the image.
// A "\n" in title forces a line break.
func Text(title string, opts Options) (*image.RGBA, error) {
	opts.defaults()
	f, err := opentype.Parse(opts.FontData)
	if err != nil {
		return nil, fmt.Errorf("render: parse font: %w", err)
	}

	img := image.NewRGBA(image.Rect(0, 0, opts.Width, opts.Height))
	draw.Draw(img, img.Bounds(), image.NewUniform(opts.Background), image.Point{}, draw.Src)
	fg := image.NewUniform(opts.Foreground)

	inset := opts.Padding
	if opts.Border {
		const bw, gap = 5, 5
		r := img.Bounds().Inset(gap)
		strokeRect(img, r, bw, opts.Foreground)
		inset += gap + bw
	}
	area := img.Bounds().Inset(inset)

	if sub := strings.TrimSpace(opts.Subtitle); sub != "" {
		subH := area.Dy() / 4
		subArea := image.Rect(area.Min.X, area.Max.Y-subH, area.Max.X, area.Max.Y)
		area.Max.Y -= subH + opts.Padding/2
		if err := drawFitted(img, f, sub, subArea, 30, fg); err != nil {
			return nil, err
		}
	}
	if err := drawFitted(img, f, title, area, opts.MaxFontSize, fg); err != nil {
		return nil, err
	}
	return img, nil
}

// TextPNG renders title and encodes it as PNG.
func TextPNG(title string, opts Options) ([]byte, error) {
	img, err := Text(title, opts)
	if err != nil {
		return nil, err
	}
	return EncodePNG(img)
}

func EncodePNG(img image.Image) ([]byte, error) {
	var buf bytes.Buffer
	enc := png.Encoder{CompressionLevel: png.BestCompression}
	if err := enc.Encode(&buf, img); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// condenseFactors are the horizontal squeezes tried for long words.
var condenseFactors = []float64{1, 0.9, 0.8}

type layout struct {
	face    font.Face
	size    float64
	lines   []string
	capH    fixed.Int26_6
	step    fixed.Int26_6
	blockH  fixed.Int26_6
	width   int // layout width before horizontal scaling
	squeeze float64
}

// fit finds the largest font size at which text fits in width x height.
func fit(f *opentype.Font, text string, width, height int, maxSize float64) (*layout, error) {
	for size := maxSize; size >= 8; size -= 2 {
		face, err := opentype.NewFace(f, &opentype.FaceOptions{Size: size, DPI: 72, Hinting: font.HintingFull})
		if err != nil {
			return nil, err
		}
		lines, ok := wrap(face, text, width)
		m := face.Metrics()
		capH := m.CapHeight
		if capH == 0 {
			capH = m.Ascent * 7 / 10
		}
		step := capH + fixed.I(int(size*0.22))
		blockH := capH + step*fixed.Int26_6(len(lines)-1)
		if ok && blockH.Ceil() <= height {
			return &layout{face: face, size: size, lines: lines, capH: capH, step: step, blockH: blockH, width: width}, nil
		}
		face.Close()
	}
	return nil, nil
}

// drawFitted draws text centered in area at the largest size that fits,
// condensing it horizontally when that allows noticeably larger letters.
func drawFitted(dst draw.Image, f *opentype.Font, text string, area image.Rectangle, maxSize float64, src image.Image) error {
	var best *layout
	var bestScore float64
	for _, c := range condenseFactors {
		l, err := fit(f, text, int(float64(area.Dx())/c), area.Dy(), maxSize)
		if err != nil {
			return err
		}
		if l == nil {
			continue
		}
		l.squeeze = c
		// Penalize squeezing so it is only used when it buys real size.
		if score := l.size * math.Sqrt(c); score > bestScore {
			if best != nil {
				best.face.Close()
			}
			best, bestScore = l, score
		} else {
			l.face.Close()
		}
	}
	if best == nil {
		return fmt.Errorf("render: %q does not fit", text)
	}
	defer best.face.Close()

	target, offset := dst, area.Min
	var tmp *image.RGBA
	if best.squeeze != 1 {
		tmp = image.NewRGBA(image.Rect(0, 0, best.width, area.Dy()))
		target, offset = tmp, image.Point{}
	}
	top := fixed.I(offset.Y) + (fixed.I(area.Dy())-best.blockH)/2
	d := font.Drawer{Dst: target, Src: src, Face: best.face}
	for i, line := range best.lines {
		w := d.MeasureString(line)
		d.Dot = fixed.Point26_6{
			X: fixed.I(offset.X) + (fixed.I(best.width)-w)/2,
			Y: top + best.capH + best.step*fixed.Int26_6(i),
		}
		d.DrawString(line)
	}
	if tmp != nil {
		xdraw.CatmullRom.Scale(dst, area, tmp, tmp.Bounds(), xdraw.Over, nil)
	}
	return nil
}

// wrap greedily word-wraps text to width. ok is false if a word is too wide.
func wrap(face font.Face, text string, width int) (lines []string, ok bool) {
	max := fixed.I(width)
	for _, para := range strings.Split(text, "\n") {
		words := strings.Fields(para)
		if len(words) == 0 {
			lines = append(lines, "")
			continue
		}
		cur := words[0]
		for _, w := range words[1:] {
			if font.MeasureString(face, cur+" "+w) <= max {
				cur += " " + w
			} else {
				lines = append(lines, cur)
				cur = w
			}
		}
		lines = append(lines, cur)
	}
	for _, l := range lines {
		if font.MeasureString(face, l) > max {
			return lines, false
		}
	}
	return lines, true
}

func strokeRect(img draw.Image, r image.Rectangle, w int, c color.Color) {
	u := image.NewUniform(c)
	draw.Draw(img, image.Rect(r.Min.X, r.Min.Y, r.Max.X, r.Min.Y+w), u, image.Point{}, draw.Src)
	draw.Draw(img, image.Rect(r.Min.X, r.Max.Y-w, r.Max.X, r.Max.Y), u, image.Point{}, draw.Src)
	draw.Draw(img, image.Rect(r.Min.X, r.Min.Y, r.Min.X+w, r.Max.Y), u, image.Point{}, draw.Src)
	draw.Draw(img, image.Rect(r.Max.X-w, r.Min.Y, r.Max.X, r.Max.Y), u, image.Point{}, draw.Src)
}
