//go:build darwin && !cgo

package busytag

func findByUSB() ([]string, bool) { return nil, false }
