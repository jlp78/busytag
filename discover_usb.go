//go:build !darwin || cgo

package busytag

import (
	"strings"

	"go.bug.st/serial/enumerator"
)

func findByUSB() ([]string, bool) {
	ports, err := enumerator.GetDetailedPortsList()
	if err != nil {
		return nil, false
	}
	var found []string
	for _, p := range ports {
		if !p.IsUSB || !strings.EqualFold(p.VID, VendorID) || !strings.EqualFold(p.PID, ProductID) {
			continue
		}
		// macOS lists both tty.* and cu.*; cu.* doesn't wait for carrier.
		if strings.HasPrefix(p.Name, "/dev/tty.") {
			continue
		}
		found = append(found, p.Name)
	}
	return found, true
}
