package busytag

import (
	"bytes"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"go.bug.st/serial"
)

// fakePort emulates a Busy Tag. queryOK selects firmware 3.x behavior
// (single-value replies followed by OK).
type fakePort struct {
	mu      sync.Mutex
	out     bytes.Buffer
	in      []byte
	files   map[string][]byte
	queryOK bool
	upload  *struct {
		name string
		size int
	}
}

func newFake(queryOK bool) *fakePort {
	return &fakePort{files: map[string][]byte{"def.png": []byte("PNGDATA")}, queryOK: queryOK}
}

func (f *fakePort) Read(p []byte) (int, error) {
	f.mu.Lock()
	n, _ := f.out.Read(p)
	f.mu.Unlock()
	if n == 0 {
		time.Sleep(time.Millisecond)
	}
	return n, nil
}

func (f *fakePort) Write(p []byte) (int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.in = append(f.in, p...)
	for {
		if f.upload != nil {
			if len(f.in) < f.upload.size {
				return len(p), nil
			}
			f.files[f.upload.name] = append([]byte(nil), f.in[:f.upload.size]...)
			f.in = f.in[f.upload.size:]
			f.upload = nil
			f.out.WriteString("\r\nOK\r\n")
			continue
		}
		i := bytes.Index(f.in, []byte("\r\n"))
		if i < 0 {
			return len(p), nil
		}
		line := string(f.in[:i])
		f.in = f.in[i+2:]
		f.handle(line)
	}
}

func (f *fakePort) value(s string) {
	f.out.WriteString(s + "\r\n")
	if f.queryOK {
		f.out.WriteString("OK\r\n")
	}
}

func (f *fakePort) handle(line string) {
	cmd, arg, _ := strings.Cut(line, "=")
	switch cmd {
	case "AT":
		f.out.WriteString("OK\r\n")
	case "AT+GDN":
		f.value("+DN:busytag-ABCDEF")
	case "AT+GFV":
		f.value("+FV:2.0")
	case "AT+DB?":
		f.value("+DB:80")
	case "AT+SP":
		if _, ok := f.files[arg]; !ok {
			f.out.WriteString("ERROR:3\r\n")
			return
		}
		f.out.WriteString("OK\r\n+evn:SP," + arg + "\r\n\r\n")
	case "AT+SC":
		f.out.WriteString("+evn:PP,0\r\nOK\r\n")
	case "AT+GFL":
		for n, d := range f.files {
			fmt.Fprintf(&f.out, "+FL:%s,png,%d\r\n", n, len(d))
		}
		f.out.WriteString("OK\r\n")
	case "AT+UF":
		var name string
		var size int
		n, s, _ := strings.Cut(arg, ",")
		name = n
		fmt.Sscanf(s, "%d", &size)
		f.upload = &struct {
			name string
			size int
		}{name, size}
		f.out.WriteString(">\r\n")
	case "AT+GF":
		d, ok := f.files[arg]
		if !ok {
			f.out.WriteString("ERROR:3\r\n")
			return
		}
		fmt.Fprintf(&f.out, "+GF:%s,%d\r\n\r\n", arg, len(d))
		f.out.Write(d)
		f.out.WriteString("\r\nOK\r\n")
	default:
		f.out.WriteString("ERROR:1\r\n")
	}
}

func (f *fakePort) SetMode(*serial.Mode) error                           { return nil }
func (f *fakePort) Drain() error                                         { return nil }
func (f *fakePort) ResetInputBuffer() error                              { return nil }
func (f *fakePort) ResetOutputBuffer() error                             { return nil }
func (f *fakePort) SetDTR(bool) error                                    { return nil }
func (f *fakePort) SetRTS(bool) error                                    { return nil }
func (f *fakePort) GetModemStatusBits() (*serial.ModemStatusBits, error) { return nil, nil }
func (f *fakePort) SetReadTimeout(time.Duration) error                   { return nil }
func (f *fakePort) Close() error                                         { return nil }
func (f *fakePort) Break(time.Duration) error                            { return nil }

func newTestDevice(t *testing.T, queryOK bool) (*Device, *fakePort) {
	t.Helper()
	fp := newFake(queryOK)
	d := &Device{port: fp, path: "fake", Timeout: time.Second}
	if err := d.Ping(); err != nil {
		t.Fatal(err)
	}
	d.detectQueryOK()
	if d.queryOK != queryOK {
		t.Fatalf("queryOK = %v, want %v", d.queryOK, queryOK)
	}
	return d, fp
}

func TestProtocol(t *testing.T) {
	for _, fw3 := range []bool{false, true} {
		t.Run(fmt.Sprintf("queryOK=%v", fw3), func(t *testing.T) {
			d, fp := newTestDevice(t, fw3)
			var events []string
			d.OnEvent = func(e string) { events = append(events, e) }

			if b, err := d.Brightness(); err != nil || b != 80 {
				t.Fatalf("Brightness = %d, %v", b, err)
			}
			if err := d.SetLEDs(AllLEDs, "#ff0000"); err != nil {
				t.Fatal(err)
			}
			data := bytes.Repeat([]byte{0x89, 'P', '\r', '\n'}, 1000)
			if err := d.Upload("x.png", data); err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(fp.files["x.png"], data) {
				t.Fatal("uploaded data mismatch")
			}
			got, err := d.Download("x.png")
			if err != nil || !bytes.Equal(got, data) {
				t.Fatalf("download mismatch: %v", err)
			}
			if err := d.ShowPicture("x.png"); err != nil {
				t.Fatal(err)
			}
			files, err := d.Files()
			if err != nil || len(files) != 2 {
				t.Fatalf("Files = %v, %v", files, err)
			}
			if err := d.ShowPicture("nope.png"); err == nil {
				t.Fatal("expected error")
			} else if de, ok := err.(*DeviceError); !ok || de.Code != 3 {
				t.Fatalf("err = %v", err)
			}
			// Make sure stream stays in sync after the error.
			if name, err := d.query("AT+GDN", "DN"); err != nil || name != "busytag-ABCDEF" {
				t.Fatalf("GDN = %q, %v", name, err)
			}
			if len(events) == 0 {
				t.Fatal("expected +evn events")
			}
		})
	}
}
