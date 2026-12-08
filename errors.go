package busytag

import (
	"fmt"
	"strconv"
	"strings"
)

// DeviceError is an "ERROR:<code>" response from the device.
type DeviceError struct {
	Code int
}

var errorText = map[int]string{
	-1: "none",
	0:  "unknown error",
	1:  "unknown command",
	2:  "invalid argument",
	3:  "file not found",
	4:  "invalid size",
	5:  "storage not mounted",
	6:  "file list error",
	7:  "storage info error",
	8:  "memory allocation error",
	9:  "wi-fi scan error",
	10: "token error",
	11: "sensor error",
	12: "file delete error",
	13: "file reception timeout",
}

func (e *DeviceError) Error() string {
	if t, ok := errorText[e.Code]; ok {
		return fmt.Sprintf("busytag: device error %d (%s)", e.Code, t)
	}
	return fmt.Sprintf("busytag: device error %d", e.Code)
}

func parseError(line string) error {
	code, err := strconv.Atoi(strings.TrimSpace(strings.TrimPrefix(line, "ERROR:")))
	if err != nil {
		return fmt.Errorf("busytag: %s", line)
	}
	return &DeviceError{Code: code}
}
