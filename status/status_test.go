package status

import "testing"

func TestPresetsRender(t *testing.T) {
	seen := map[string]bool{}
	for _, p := range Presets {
		for _, n := range append([]string{p.Name}, p.Aliases...) {
			if seen[n] {
				t.Errorf("duplicate preset name %q", n)
			}
			seen[n] = true
		}
		if _, err := p.Render(); err != nil {
			t.Errorf("%s: %v", p.Name, err)
		}
		if _, err := p.LEDHex(); err != nil {
			t.Errorf("%s: %v", p.Name, err)
		}
	}
}

func TestLookup(t *testing.T) {
	if p, ok := Lookup("OK"); !ok || p.Name != "available" {
		t.Errorf("Lookup(OK) = %v, %v", p.Name, ok)
	}
	if _, ok := Lookup("nope"); ok {
		t.Error("Lookup(nope) succeeded")
	}
}

func TestDeviceFile(t *testing.T) {
	p, _ := Lookup("busy")
	if got := p.DeviceFile([]byte("x")); got != "st-busy-2d711642.png" {
		t.Errorf("DeviceFile = %s", got)
	}
	c := Custom("hi", "", "navy", "", "", true)
	if got := c.DeviceFile([]byte("x")); got[:3] != "tx-" {
		t.Errorf("custom DeviceFile = %s", got)
	}
	if hex, _ := c.LEDHex(); hex == "000000" {
		t.Error("custom LED should derive from background")
	}
}
