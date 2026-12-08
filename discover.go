package busytag

import (
	"runtime"
	"strings"
	"time"

	"go.bug.st/serial"
)

// Find returns the serial port paths of connected Busy Tag devices.
//
// It first matches USB vendor/product IDs. If USB enumeration is unavailable
// or finds nothing (e.g. a macOS build without cgo) it probes likely ports
// with AT+GDN.
func Find() ([]string, error) {
	if ports, ok := findByUSB(); ok && len(ports) > 0 {
		return ports, nil
	}
	candidates, err := serial.GetPortsList()
	if err != nil {
		return nil, err
	}
	var found []string
	for _, p := range candidates {
		if !likelyPort(p) {
			continue
		}
		if probe(p) {
			found = append(found, p)
		}
	}
	return found, nil
}

func likelyPort(p string) bool {
	switch runtime.GOOS {
	case "windows":
		return strings.HasPrefix(strings.ToUpper(p), "COM")
	case "darwin":
		return strings.HasPrefix(p, "/dev/cu.usbmodem")
	default:
		return strings.HasPrefix(p, "/dev/ttyACM")
	}
}

func probe(path string) bool {
	p, err := serial.Open(path, &serial.Mode{BaudRate: BaudRate})
	if err != nil {
		return false
	}
	defer p.Close()
	_ = p.SetReadTimeout(50 * time.Millisecond)
	d := &Device{port: p, path: path, Timeout: 700 * time.Millisecond}
	d.drain()
	name, err := d.query("AT+GDN", "DN")
	return err == nil && strings.HasPrefix(strings.ToLower(name), "busytag")
}
