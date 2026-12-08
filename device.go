// Package busytag talks to Busy Tag status displays over their USB CDC serial
// port using the documented AT command protocol (firmware 2.x and 3.x).
package busytag

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
	"sync"
	"time"

	"go.bug.st/serial"
)

const (
	BaudRate = 460800

	// USB identifiers reported by Busy Tag devices.
	VendorID  = "303A"
	ProductID = "81DF"

	// Display resolution.
	Width  = 240
	Height = 280

	// AllLEDs is the pin mask selecting all seven LEDs.
	AllLEDs = 127
)

var ErrTimeout = errors.New("busytag: timed out waiting for device")

// Device is an open connection to a Busy Tag.
type Device struct {
	port    serial.Port
	path    string
	buf     []byte
	mu      sync.Mutex
	queryOK bool
	Timeout time.Duration

	// OnEvent, if set, receives asynchronous "+evn:" lines.
	OnEvent func(string)
	// Debug, if set, receives every line written to and read from the device.
	Debug func(dir, line string)
}

// Open opens the serial port at path and verifies a Busy Tag is listening.
func Open(path string) (*Device, error) {
	p, err := serial.Open(path, &serial.Mode{BaudRate: BaudRate})
	if err != nil {
		return nil, fmt.Errorf("busytag: open %s: %w", path, err)
	}
	if err := p.SetReadTimeout(50 * time.Millisecond); err != nil {
		p.Close()
		return nil, err
	}
	d := &Device{port: p, path: path, Timeout: 3 * time.Second}
	d.drain()
	if err := d.Ping(); err != nil {
		p.Close()
		return nil, fmt.Errorf("busytag: %s did not respond: %w", path, err)
	}
	d.detectQueryOK()
	return d, nil
}

// OpenAuto opens path if non-empty, otherwise the first Busy Tag found.
func OpenAuto(path string) (*Device, error) {
	if path != "" {
		return Open(path)
	}
	ports, err := Find()
	if err != nil {
		return nil, err
	}
	if len(ports) == 0 {
		return nil, errors.New("busytag: no device found (is the Busy Tag app holding the port?)")
	}
	return Open(ports[0])
}

func (d *Device) Path() string { return d.path }

func (d *Device) Close() error { return d.port.Close() }

// drain discards anything already buffered by the device.
func (d *Device) drain() {
	tmp := make([]byte, 4096)
	for i := 0; i < 20; i++ {
		n, err := d.port.Read(tmp)
		if err != nil || n == 0 {
			break
		}
	}
	d.buf = d.buf[:0]
}

func (d *Device) fill() error {
	tmp := make([]byte, 4096)
	n, err := d.port.Read(tmp)
	if err != nil {
		return err
	}
	d.buf = append(d.buf, tmp[:n]...)
	return nil
}

func (d *Device) readLine(deadline time.Time) (string, error) {
	for {
		if i := bytes.IndexByte(d.buf, '\n'); i >= 0 {
			line := strings.TrimRight(string(d.buf[:i]), "\r")
			d.buf = d.buf[i+1:]
			if d.Debug != nil {
				d.Debug("<", line)
			}
			return line, nil
		}
		if time.Now().After(deadline) {
			return "", ErrTimeout
		}
		if err := d.fill(); err != nil {
			return "", err
		}
	}
}

func (d *Device) readFull(n int, deadline time.Time) ([]byte, error) {
	for len(d.buf) < n {
		if time.Now().After(deadline) {
			return nil, ErrTimeout
		}
		if err := d.fill(); err != nil {
			return nil, err
		}
	}
	out := make([]byte, n)
	copy(out, d.buf[:n])
	d.buf = d.buf[n:]
	return out, nil
}

// waitPrompt waits for the ">" data prompt, which may not end in a newline.
func (d *Device) waitPrompt(deadline time.Time) error {
	for {
		d.buf = bytes.TrimLeft(d.buf, "\r\n")
		if len(d.buf) > 0 {
			if d.buf[0] == '>' {
				d.buf = bytes.TrimLeft(d.buf[1:], " \r\n")
				return nil
			}
			if i := bytes.IndexByte(d.buf, '\n'); i >= 0 {
				line, _ := d.readLine(deadline)
				if err := d.classify(line); err != nil {
					return err
				}
				continue
			}
		}
		if time.Now().After(deadline) {
			return ErrTimeout
		}
		if err := d.fill(); err != nil {
			return err
		}
	}
}

// classify handles async/error lines. It returns an error for ERROR lines.
func (d *Device) classify(line string) error {
	switch {
	case strings.HasPrefix(line, "ERROR"):
		return parseError(line)
	case strings.HasPrefix(line, "+evn:"):
		if d.OnEvent != nil {
			d.OnEvent(strings.TrimPrefix(line, "+evn:"))
		}
	}
	return nil
}

func (d *Device) write(s string) error {
	if d.Debug != nil {
		d.Debug(">", s)
	}
	_, err := io.WriteString(d.port, s+"\r\n")
	return err
}

// Exec sends a raw AT command and returns the data lines preceding "OK".
// Event and log lines are filtered out.
func (d *Device) Exec(cmd string) ([]string, error) {
	return d.ExecTimeout(cmd, d.Timeout)
}

func (d *Device) ExecTimeout(cmd string, timeout time.Duration) ([]string, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if err := d.write(cmd); err != nil {
		return nil, err
	}
	return d.collect(cmd, time.Now().Add(timeout))
}

func (d *Device) collect(cmd string, deadline time.Time) ([]string, error) {
	var out []string
	for {
		line, err := d.readLine(deadline)
		if err != nil {
			return out, err
		}
		switch {
		case line == "" || line == cmd || strings.HasPrefix(line, "+log:"):
		case line == "OK":
			return out, nil
		case strings.HasPrefix(line, "ERROR"), strings.HasPrefix(line, "+evn:"):
			if err := d.classify(line); err != nil {
				return out, err
			}
		default:
			out = append(out, line)
		}
	}
}

// query runs cmd and returns the value of its "+PREFIX:" line. Firmware 2.x
// sends only that line; 3.x follows it with "OK".
func (d *Device) query(cmd, prefix string) (string, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if err := d.write(cmd); err != nil {
		return "", err
	}
	deadline := time.Now().Add(d.Timeout)
	p := "+" + prefix + ":"
	for {
		line, err := d.readLine(deadline)
		if err != nil {
			return "", err
		}
		if err := d.classify(line); err != nil {
			return "", err
		}
		if strings.HasPrefix(line, p) {
			if d.queryOK {
				if _, err := d.collect(cmd, deadline); err != nil {
					return "", err
				}
			}
			return strings.TrimPrefix(line, p), nil
		}
	}
}

// detectQueryOK checks whether single-value queries are followed by "OK".
func (d *Device) detectQueryOK() {
	if _, err := d.query("AT+GFV", "FV"); err != nil {
		return
	}
	line, err := d.readLine(time.Now().Add(250 * time.Millisecond))
	d.queryOK = err == nil && line == "OK"
}

func (d *Device) Ping() error {
	_, err := d.Exec("AT")
	return err
}

// Info describes a device.
type Info struct {
	Port         string
	Name         string
	Manufacturer string
	ID           string
	Firmware     string
	Hardware     string
	TotalStorage int64
	FreeStorage  int64
	Brightness   int
	Picture      string
}

func (d *Device) Info() (Info, error) {
	info := Info{Port: d.path}
	var err error
	if info.Name, err = d.query("AT+GDN", "DN"); err != nil {
		return info, err
	}
	info.Manufacturer, _ = d.query("AT+GMN", "MN")
	info.ID, _ = d.query("AT+GID", "ID")
	info.Firmware, _ = d.query("AT+GFV", "FV")
	info.Hardware, _ = d.query("AT+GHV", "HV")
	if s, err := d.query("AT+GTSS", "TSS"); err == nil {
		info.TotalStorage, _ = strconv.ParseInt(s, 10, 64)
	}
	info.FreeStorage, _ = d.FreeStorage()
	info.Brightness, _ = d.Brightness()
	info.Picture, _ = d.Picture()
	return info, nil
}

func (d *Device) FreeStorage() (int64, error) {
	s, err := d.query("AT+GFSS", "FSS")
	if err != nil {
		return 0, err
	}
	return strconv.ParseInt(s, 10, 64)
}

// Display

func (d *Device) Brightness() (int, error) {
	s, err := d.query("AT+DB?", "DB")
	if err != nil {
		return 0, err
	}
	return strconv.Atoi(s)
}

func (d *Device) SetBrightness(level int) error {
	if level < 1 || level > 100 {
		return fmt.Errorf("busytag: brightness %d out of range 1-100", level)
	}
	_, err := d.Exec(fmt.Sprintf("AT+DB=%d", level))
	return err
}

// ShowPicture displays an image already stored on the device.
func (d *Device) ShowPicture(name string) error {
	_, err := d.Exec("AT+SP=" + name)
	return err
}

// Picture returns the name of the image currently displayed.
func (d *Device) Picture() (string, error) {
	return d.query("AT+SP?", "SP")
}

// FillColor fills the screen with a solid color (firmware 3.x only).
func (d *Device) FillColor(hex string) error {
	_, err := d.Exec("AT+DC=" + normHex(hex))
	return err
}

// LEDs

// SetLEDs sets a solid color on the LEDs selected by mask (1-127).
func (d *Device) SetLEDs(mask int, hex string) error {
	_, err := d.Exec(fmt.Sprintf("AT+SC=%d,%s", mask, normHex(hex)))
	return err
}

func (d *Device) LEDs() (mask int, hex string, err error) {
	s, err := d.query("AT+SC?", "SC")
	if err != nil {
		return 0, "", err
	}
	m, h, _ := strings.Cut(s, ",")
	mask, _ = strconv.Atoi(m)
	return mask, h, nil
}

// PatternStep is one step of a custom LED pattern. Speed and Delay are in ms.
type PatternStep struct {
	Mask  int
	Color string
	Speed int
	Delay int
}

func (s PatternStep) String() string {
	return fmt.Sprintf("%d,%s,%d,%d", s.Mask, normHex(s.Color), s.Speed, s.Delay)
}

// SetPattern uploads a custom LED pattern. Call PlayPattern to start it.
func (d *Device) SetPattern(steps []PatternStep) error {
	if len(steps) == 0 {
		return errors.New("busytag: empty pattern")
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	deadline := time.Now().Add(d.Timeout)
	if err := d.write(fmt.Sprintf("AT+CP=%d", len(steps))); err != nil {
		return err
	}
	if err := d.waitPrompt(deadline); err != nil {
		return err
	}
	for _, s := range steps {
		if err := d.write("+CP:" + s.String()); err != nil {
			return err
		}
	}
	_, err := d.collect("", deadline)
	return err
}

// PlayPattern plays the current pattern; repeat 255 loops forever.
func (d *Device) PlayPattern(repeat int) error {
	_, err := d.Exec(fmt.Sprintf("AT+PP=1,%d", repeat))
	return err
}

func (d *Device) StopPattern() error {
	_, err := d.Exec("AT+PP=0,0")
	return err
}

// Builtin activates one of the built-in LED animations (0-24) and plays it
// forever.
func (d *Device) Builtin(id int) error {
	if _, err := d.Exec(fmt.Sprintf("AT+DP=%d", id)); err != nil {
		return err
	}
	return d.PlayPattern(255)
}

// BuiltinPatterns lists the built-in LED animations.
func (d *Device) BuiltinPatterns() (map[int]string, error) {
	lines, err := d.Exec("AT+GDPL")
	if err != nil {
		return nil, err
	}
	out := map[int]string{}
	for _, l := range lines {
		id, name, ok := strings.Cut(strings.TrimPrefix(l, "+DPL:"), ",")
		if !ok {
			continue
		}
		if n, err := strconv.Atoi(id); err == nil {
			out[n] = name
		}
	}
	return out, nil
}

// Files

type File struct {
	Name string
	Type string
	Size int64
}

// Files lists every file stored on the device.
func (d *Device) Files() ([]File, error) {
	lines, err := d.Exec("AT+GFL")
	if err != nil {
		return nil, err
	}
	var out []File
	for _, l := range lines {
		if !strings.HasPrefix(l, "+FL:") {
			continue
		}
		parts := strings.Split(strings.TrimPrefix(l, "+FL:"), ",")
		if len(parts) < 3 {
			continue
		}
		size, _ := strconv.ParseInt(parts[len(parts)-1], 10, 64)
		out = append(out, File{
			Name: strings.Join(parts[:len(parts)-2], ","),
			Type: parts[len(parts)-2],
			Size: size,
		})
	}
	return out, nil
}

// Upload stores data on the device under name, replacing any existing file.
func (d *Device) Upload(name string, data []byte) error {
	if strings.ContainsAny(name, ",\r\n") {
		return fmt.Errorf("busytag: invalid file name %q", name)
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	if err := d.write(fmt.Sprintf("AT+UF=%s,%d", name, len(data))); err != nil {
		return err
	}
	if err := d.waitPrompt(time.Now().Add(d.Timeout)); err != nil {
		return err
	}
	const chunk = 1024
	for off := 0; off < len(data); off += chunk {
		end := min(off+chunk, len(data))
		if _, err := d.port.Write(data[off:end]); err != nil {
			return err
		}
	}
	// The device allows 10s for the payload; give it time to write flash.
	_, err := d.collect("", time.Now().Add(30*time.Second))
	return err
}

// Download reads a file from the device.
func (d *Device) Download(name string) ([]byte, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if err := d.write("AT+GF=" + name); err != nil {
		return nil, err
	}
	deadline := time.Now().Add(30 * time.Second)
	var size int
	for {
		line, err := d.readLine(deadline)
		if err != nil {
			return nil, err
		}
		if err := d.classify(line); err != nil {
			return nil, err
		}
		if strings.HasPrefix(line, "+GF:") {
			i := strings.LastIndexByte(line, ',')
			if size, err = strconv.Atoi(line[i+1:]); err != nil {
				return nil, fmt.Errorf("busytag: bad +GF line %q", line)
			}
			break
		}
	}
	// Payload is framed as "\r\n" <data> "\r\nOK\r\n".
	raw, err := d.readFull(size+8, deadline)
	if err != nil {
		return nil, err
	}
	if !bytes.HasPrefix(raw, []byte("\r\n")) || !bytes.HasSuffix(raw, []byte("\r\nOK\r\n")) {
		return nil, errors.New("busytag: unexpected download framing")
	}
	return raw[2 : len(raw)-6], nil
}

func (d *Device) Delete(name string) error {
	_, err := d.Exec("AT+DF=" + name)
	return err
}

func (d *Device) Restart() error {
	return d.write("AT+RST")
}

func normHex(s string) string {
	return strings.ToUpper(strings.TrimPrefix(s, "#"))
}
