// Package status defines named status presets and applies statuses
// (preset or custom text) to a Busy Tag.
package status

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"sort"
	"strings"

	"github.com/jlp78/busytag"
	"github.com/jlp78/busytag/render"
)

// NoPattern means the LEDs show a solid color instead of an animation.
const NoPattern = -1

// Status is something to show: an image plus an LED state.
type Status struct {
	Name       string   `json:"name"`
	Title      string   `json:"title"`
	Subtitle   string   `json:"subtitle,omitempty"`
	Background string   `json:"background"`
	Foreground string   `json:"foreground,omitempty"`
	Border     bool     `json:"border,omitempty"`
	LED        string   `json:"led"`               // solid LED color; "off" or "000000" for off
	LEDPattern int      `json:"led_pattern"`       // built-in pattern ID, or NoPattern
	Aliases    []string `json:"aliases,omitempty"` // alternate names
}

func preset(name, title, sub, bg, fg, led string, aliases ...string) Status {
	return Status{Name: name, Title: title, Subtitle: sub, Background: bg, Foreground: fg,
		Border: true, LED: led, LEDPattern: NoPattern, Aliases: aliases}
}

// Presets is the built-in status set.
var Presets = []Status{
	preset("available", "OK TO TALK", "", "#2E7D32", "", "00FF00", "ok", "free", "open"),
	preset("busy", "BUSY", "", "#C62828", "", "FF0000"),
	preset("meeting", "IN A MEETING", "", "#D84315", "", "FF2000", "mtg"),
	preset("call", "ON A CALL", "", "#AD1457", "", "FF0040", "phone"),
	preset("dnd", "DO NOT DISTURB", "", "#7F0000", "", "FF0000", "do-not-disturb"),
	preset("focus", "FOCUS TIME", "Please don't interrupt", "#4527A0", "", "6000FF", "heads-down"),
	preset("headphones", "HEADPHONES ON", "Tap my shoulder", "#283593", "", "0030FF"),
	preset("brb", "BE RIGHT BACK", "", "#FBC02D", "#000000", "FFA000"),
	preset("away", "AWAY", "", "#616161", "", "FFA000"),
	preset("lunch", "OUT TO LUNCH", "", "#00838F", "", "00FFFF"),
	preset("oncall", "ON CALL", "Ops pager active", "#1565C0", "", "0060FF", "pager"),
	{Name: "onair", Title: "ON AIR", Subtitle: "Recording", Background: "#000000",
		Foreground: "#FF1744", Border: true, LED: "FF0000", LEDPattern: 17, Aliases: []string{"recording", "live"}},
	{Name: "off", Title: "OFF", Background: "#000000", Foreground: "#424242", LED: "off",
		LEDPattern: NoPattern, Aliases: []string{"offline"}},
}

// Lookup finds a preset by name or alias.
func Lookup(name string) (Status, bool) {
	name = strings.ToLower(name)
	for _, p := range Presets {
		if p.Name == name {
			return p, true
		}
		for _, a := range p.Aliases {
			if a == name {
				return p, true
			}
		}
	}
	return Status{}, false
}

// Names returns all preset names, sorted.
func Names() []string {
	var n []string
	for _, p := range Presets {
		n = append(n, p.Name)
	}
	sort.Strings(n)
	return n
}

// Custom builds an ad-hoc text status.
func Custom(text, subtitle, bg, fg, led string, border bool) Status {
	if bg == "" {
		bg = "black"
	}
	if led == "" {
		led = "off"
		if c, err := render.ParseColor(bg); err == nil {
			led = render.Hex(render.Vivid(c))
		}
	}
	return Status{Name: "custom", Title: text, Subtitle: subtitle, Background: bg,
		Foreground: fg, Border: border, LED: led, LEDPattern: NoPattern}
}

// Render draws the status image as PNG.
func (s Status) Render() ([]byte, error) {
	bg, err := render.ParseColor(s.Background)
	if err != nil {
		return nil, err
	}
	opts := render.Options{Background: bg, Subtitle: s.Subtitle, Border: s.Border}
	if s.Foreground != "" {
		if opts.Foreground, err = render.ParseColor(s.Foreground); err != nil {
			return nil, err
		}
	}
	return render.TextPNG(s.Title, opts)
}

// LEDHex resolves the LED color to "RRGGBB" ("000000" for off).
func (s Status) LEDHex() (string, error) {
	if s.LED == "" || strings.EqualFold(s.LED, "off") {
		return "000000", nil
	}
	c, err := render.ParseColor(s.LED)
	if err != nil {
		return "", err
	}
	return render.Hex(c), nil
}

// filePrefix groups device files so stale versions can be cleaned up.
// Presets each get their own prefix; all custom text shares one.
func (s Status) filePrefix() string {
	if s.Name == "custom" || s.Name == "" {
		return "tx-"
	}
	return "st-" + s.Name + "-"
}

// DeviceFile returns the on-device file name for rendered content. The name
// embeds a content hash so changed images are re-uploaded automatically.
func (s Status) DeviceFile(png []byte) string {
	sum := sha256.Sum256(png)
	return s.filePrefix() + hex.EncodeToString(sum[:4]) + ".png"
}

// ApplyOptions tweak Apply.
type ApplyOptions struct {
	NoLED bool // leave LEDs untouched
	Force bool // re-upload even if the file exists
	Log   func(format string, args ...any)
}

// Apply renders s, uploads it if needed, shows it, and sets the LEDs.
func Apply(d *busytag.Device, s Status, o ApplyOptions) error {
	png, err := s.Render()
	if err != nil {
		return err
	}
	return ApplyImage(d, s, png, o)
}

// ApplyImage is Apply with a pre-rendered (or user-supplied) image.
func ApplyImage(d *busytag.Device, s Status, png []byte, o ApplyOptions) error {
	logf := o.Log
	if logf == nil {
		logf = func(string, ...any) {}
	}
	name := s.DeviceFile(png)
	files, err := d.Files()
	if err != nil {
		return fmt.Errorf("list files: %w", err)
	}
	have := false
	for _, f := range files {
		if f.Name == name && f.Size == int64(len(png)) {
			have = true
		}
	}
	if !have || o.Force {
		logf("uploading %s (%d bytes)", name, len(png))
		if err := d.Upload(name, png); err != nil {
			return fmt.Errorf("upload %s: %w", name, err)
		}
	}
	if err := d.ShowPicture(name); err != nil {
		return fmt.Errorf("show %s: %w", name, err)
	}
	for _, f := range files {
		if f.Name != name && strings.HasPrefix(f.Name, s.filePrefix()) {
			logf("removing stale %s", f.Name)
			_ = d.Delete(f.Name)
		}
	}
	if o.NoLED {
		return nil
	}
	return SetLEDs(d, s)
}

// SetLEDs applies only the LED portion of s.
func SetLEDs(d *busytag.Device, s Status) error {
	if s.LEDPattern != NoPattern {
		return d.Builtin(s.LEDPattern)
	}
	hex, err := s.LEDHex()
	if err != nil {
		return err
	}
	_ = d.StopPattern()
	return d.SetLEDs(busytag.AllLEDs, hex)
}
