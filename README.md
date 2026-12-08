# busytag

A cross-platform Go library and CLI for [Busy Tag](https://www.busytag.com)
status displays. It runs on Linux, macOS and Windows, has no runtime
dependencies, and generates status images on the fly.

It talks to the device over its USB serial port using the documented
[AT command protocol](https://busy-tag.github.io/hardware/at-commands). It
supports firmware 2.x (original Busy Tag) and 3.x (Busy Tag 2).

<p>
<img src="images/available.png" width="80"> <img src="images/busy.png" width="80">
<img src="images/meeting.png" width="80"> <img src="images/call.png" width="80">
<img src="images/dnd.png" width="80"> <img src="images/focus.png" width="80">
<img src="images/headphones.png" width="80"> <img src="images/brb.png" width="80">
<img src="images/away.png" width="80"> <img src="images/lunch.png" width="80">
<img src="images/oncall.png" width="80"> <img src="images/onair.png" width="80">
</p>

## Install

```sh
go install github.com/jlp78/busytag/cmd/busytag@latest
```

Or build from source with `make build`, or cross-compile for every platform
with `make dist`.

## Usage

```sh
busytag status busy                 # show a preset (uploads the image if needed)
busytag status available            # aliases: ok, free, open
busytag presets                     # list presets

busytag text "Back at 2pm"          # custom message, rendered on the fly
busytag text "DEPLOYING" --bg orange --sub "prod freeze"
busytag text 'Do not\nenter' --bg darkred --led red --no-border

busytag led red                     # LEDs only
busytag led off
busytag led pattern                 # list built-in LED animations
busytag led pattern 24              # rainbow

busytag info                        # device details
busytag files                       # list stored files
busytag upload my.gif --show        # your own 240x280 PNG/GIF
busytag rm old.png
busytag brightness 60
busytag raw AT+GDPL                 # any AT command

busytag render --all -o images/     # write preset PNGs (no device needed)
busytag render --text "Hi" --bg teal -o hi.png
```

The device is found automatically by USB ID (`303A:81DF`). Use `--port` or
`BUSYTAG_PORT` to choose one yourself. `--debug` logs all serial traffic.

Colors can be names (`red`, `green`, `blue`, `navy`, `amber`, `orange`,
`purple`, `indigo`, `pink`, `teal`, `cyan`, `gray`, `darkred`, …) or hex
(`#1565C0`, `1565C0`, `#fff`).

### Presets

| Name | Text | LED |
|------|------|-----|
| `available` | OK TO TALK | green |
| `busy` | BUSY | red |
| `meeting` | IN A MEETING | red-orange |
| `call` | ON A CALL | pink-red |
| `dnd` | DO NOT DISTURB | red |
| `focus` | FOCUS TIME | violet |
| `headphones` | HEADPHONES ON | blue |
| `brb` | BE RIGHT BACK | amber |
| `away` | AWAY | amber |
| `lunch` | OUT TO LUNCH | cyan |
| `oncall` | ON CALL | blue |
| `onair` | ON AIR | red pulses |
| `off` | OFF | off |

### How images are managed

Each status is rendered to a 240×280 PNG and stored on the device under a
name containing a hash of its content, such as `st-busy-85c38463.png`.
Switching to a status that is already on the device sends no data. If an
image changes, the new version is uploaded and the old one is deleted.
Custom text images all use the `tx-` prefix, and only the most recent one is
kept.

## Library

```go
d, err := busytag.OpenAuto("") // or busytag.Open("/dev/ttyACM0")
if err != nil { ... }
defer d.Close()

s, _ := status.Lookup("meeting")
status.Apply(d, s, status.ApplyOptions{})

status.Apply(d, status.Custom("Back at 2pm", "", "navy", "", "", true), status.ApplyOptions{})

png, _ := render.TextPNG("Hello", render.Options{Background: color.Black})
d.Upload("hello.png", png)
d.ShowPicture("hello.png")
d.SetLEDs(busytag.AllLEDs, "00FF00")
```

| Package | Purpose |
|---------|---------|
| `busytag` | Device discovery and the AT protocol: files, display, LEDs, patterns |
| `busytag/render` | Text-to-image rendering, auto-fit and word-wrap, color parsing |
| `busytag/status` | Status presets, custom statuses, upload/caching logic |

## Platform notes

- **All platforms:** only one program can hold the serial port at a time.
  Quit the official Busy Tag app if `busytag` can't find or open the device.
- **Linux:** your user needs access to `/dev/ttyACM*`. Either add yourself to
  the `dialout` (or `uucp`) group, or install the udev rule:
  `sudo cp contrib/99-busytag.rules /etc/udev/rules.d/ && sudo udevadm control --reload`.
  The rule also stops ModemManager from probing the device.
- **macOS:** builds without cgo (such as cross-compiled binaries) can't
  enumerate USB devices, so they probe `/dev/cu.usbmodem*` ports instead.
  This works the same in practice.

## Protocol notes

These are behaviors seen on real hardware that the docs don't fully cover:

- On firmware 2.x, single-value queries (`AT+GDN`, `AT+DB?`) reply with only
  `+XX:value` and no trailing `OK`. List commands (`AT+GFL`) and set commands
  do end with `OK`. The library detects which style the device uses when it
  connects.
- Asynchronous `+evn:` lines (`+evn:SP,file`, `+evn:PP,0`) can arrive
  between a command and its `OK`.
- `AT+GF` frames the payload as `\r\n<data>\r\nOK\r\n`.
