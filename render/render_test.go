package render

import (
	"bytes"
	"image/png"
	"testing"
)

func TestParseColor(t *testing.T) {
	for in, want := range map[string]string{
		"red": "C62828", "#00ff00": "00FF00", "0000ff": "0000FF", "#fff": "FFFFFF", " White ": "FFFFFF",
	} {
		c, err := ParseColor(in)
		if err != nil || Hex(c) != want {
			t.Errorf("ParseColor(%q) = %s, %v; want %s", in, Hex(c), err, want)
		}
	}
	for _, bad := range []string{"", "nope", "#12345", "zzzzzz"} {
		if _, err := ParseColor(bad); err == nil {
			t.Errorf("ParseColor(%q) succeeded", bad)
		}
	}
}

func TestVivid(t *testing.T) {
	c, _ := ParseColor("#402010")
	if got := Hex(Vivid(c)); got != "FF7F3F" {
		t.Errorf("Vivid = %s", got)
	}
}

func TestTextPNG(t *testing.T) {
	for _, text := range []string{"BUSY", "IN A MEETING", "a much longer message that has to wrap a lot", "Line one\nLine two"} {
		data, err := TextPNG(text, Options{Subtitle: "sub", Border: true})
		if err != nil {
			t.Fatalf("%q: %v", text, err)
		}
		img, err := png.Decode(bytes.NewReader(data))
		if err != nil {
			t.Fatal(err)
		}
		if b := img.Bounds(); b.Dx() != 240 || b.Dy() != 280 {
			t.Fatalf("size = %v", b)
		}
	}
}
