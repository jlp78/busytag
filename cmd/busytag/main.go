// Command busytag controls Busy Tag status displays.
package main

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/spf13/cobra"

	"github.com/jlp78/busytag"
	"github.com/jlp78/busytag/render"
	"github.com/jlp78/busytag/status"
)

var version = "dev"

var (
	flagPort    string
	flagVerbose bool
	flagDebug   bool
)

func main() {
	root := &cobra.Command{
		Use:           "busytag",
		Short:         "Control a Busy Tag status display",
		Version:       version,
		SilenceUsage:  true,
		SilenceErrors: true,
	}
	root.PersistentFlags().StringVarP(&flagPort, "port", "p", os.Getenv("BUSYTAG_PORT"), "serial port (default: auto-detect, or $BUSYTAG_PORT)")
	root.PersistentFlags().BoolVarP(&flagVerbose, "verbose", "v", false, "show progress")
	root.PersistentFlags().BoolVar(&flagDebug, "debug", false, "log serial traffic")

	root.AddCommand(
		devicesCmd(), infoCmd(), statusCmd(), textCmd(), presetsCmd(), renderCmd(),
		showCmd(), uploadCmd(), downloadCmd(), filesCmd(), rmCmd(),
		ledCmd(), brightnessCmd(), rawCmd(),
	)
	if err := root.Execute(); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

func logf(format string, args ...any) {
	if flagVerbose {
		fmt.Fprintf(os.Stderr, format+"\n", args...)
	}
}

func open() (*busytag.Device, error) {
	d, err := busytag.OpenAuto(flagPort)
	if err != nil {
		return nil, err
	}
	if flagDebug {
		d.Debug = func(dir, line string) { fmt.Fprintf(os.Stderr, "%s %q\n", dir, line) }
	}
	logf("connected to %s", d.Path())
	return d, nil
}

// withDevice opens the device, runs fn, and closes it.
func withDevice(fn func(d *busytag.Device, args []string) error) func(*cobra.Command, []string) error {
	return func(_ *cobra.Command, args []string) error {
		d, err := open()
		if err != nil {
			return err
		}
		defer d.Close()
		return fn(d, args)
	}
}

func devicesCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "devices",
		Short: "List connected Busy Tag devices",
		Args:  cobra.NoArgs,
		RunE: func(*cobra.Command, []string) error {
			ports, err := busytag.Find()
			if err != nil {
				return err
			}
			if len(ports) == 0 {
				return fmt.Errorf("no devices found")
			}
			for _, p := range ports {
				fmt.Println(p)
			}
			return nil
		},
	}
}

func infoCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "info",
		Short: "Show device information",
		Args:  cobra.NoArgs,
		RunE: withDevice(func(d *busytag.Device, _ []string) error {
			i, err := d.Info()
			if err != nil {
				return err
			}
			w := tabwriter.NewWriter(os.Stdout, 0, 2, 2, ' ', 0)
			fmt.Fprintf(w, "Port\t%s\n", i.Port)
			fmt.Fprintf(w, "Name\t%s\n", i.Name)
			fmt.Fprintf(w, "Manufacturer\t%s\n", i.Manufacturer)
			fmt.Fprintf(w, "ID\t%s\n", i.ID)
			fmt.Fprintf(w, "Firmware\t%s\n", i.Firmware)
			fmt.Fprintf(w, "Hardware\t%s\n", i.Hardware)
			fmt.Fprintf(w, "Storage\t%d / %d bytes free\n", i.FreeStorage, i.TotalStorage)
			fmt.Fprintf(w, "Brightness\t%d\n", i.Brightness)
			fmt.Fprintf(w, "Picture\t%s\n", i.Picture)
			return w.Flush()
		}),
	}
}

func statusCmd() *cobra.Command {
	var opts status.ApplyOptions
	cmd := &cobra.Command{
		Use:   "status <preset>",
		Short: "Show a preset status (see 'busytag presets')",
		Args:  cobra.ExactArgs(1),
		RunE: withDevice(func(d *busytag.Device, args []string) error {
			s, ok := status.Lookup(args[0])
			if !ok {
				return fmt.Errorf("unknown preset %q (have: %s)", args[0], strings.Join(status.Names(), ", "))
			}
			opts.Log = logf
			return status.Apply(d, s, opts)
		}),
	}
	cmd.Flags().BoolVar(&opts.NoLED, "no-led", false, "leave LEDs unchanged")
	cmd.Flags().BoolVar(&opts.Force, "force", false, "re-upload the image even if present")
	return cmd
}

type textFlags struct {
	sub, bg, fg, led string
	noBorder         bool
}

func (f *textFlags) register(cmd *cobra.Command) {
	cmd.Flags().StringVarP(&f.sub, "sub", "s", "", "subtitle (smaller text at the bottom)")
	cmd.Flags().StringVarP(&f.bg, "bg", "b", "black", "background color (name or hex)")
	cmd.Flags().StringVarP(&f.fg, "fg", "f", "", "text color (default: black or white for contrast)")
	cmd.Flags().StringVarP(&f.led, "led", "l", "", "LED color, or 'off' (default: derived from --bg)")
	cmd.Flags().BoolVar(&f.noBorder, "no-border", false, "omit the frame")
}

func (f *textFlags) status(args []string) status.Status {
	text := strings.ReplaceAll(strings.Join(args, " "), `\n`, "\n")
	return status.Custom(text, f.sub, f.bg, f.fg, f.led, !f.noBorder)
}

func textCmd() *cobra.Command {
	var tf textFlags
	var opts status.ApplyOptions
	cmd := &cobra.Command{
		Use:   "text <message...>",
		Short: "Show a custom text message",
		Long:  "Render a custom message on the fly and show it. Use \\n for explicit line breaks.\nColors: " + strings.Join(render.ColorNames(), ", ") + ", or hex.",
		Example: `  busytag text "Back at 2pm"
  busytag text "DEPLOYING" --bg orange --sub "prod freeze"
  busytag text 'Do not\nenter' --bg darkred --led red`,
		Args: cobra.MinimumNArgs(1),
		RunE: withDevice(func(d *busytag.Device, args []string) error {
			opts.Log = logf
			return status.Apply(d, tf.status(args), opts)
		}),
	}
	tf.register(cmd)
	cmd.Flags().BoolVar(&opts.NoLED, "no-led", false, "leave LEDs unchanged")
	return cmd
}

func presetsCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "presets",
		Short: "List built-in status presets",
		Args:  cobra.NoArgs,
		RunE: func(*cobra.Command, []string) error {
			w := tabwriter.NewWriter(os.Stdout, 0, 2, 2, ' ', 0)
			fmt.Fprintln(w, "NAME\tTEXT\tLED\tALIASES")
			for _, p := range status.Presets {
				led := p.LED
				if p.LEDPattern != status.NoPattern {
					led = fmt.Sprintf("pattern %d", p.LEDPattern)
				}
				fmt.Fprintf(w, "%s\t%s\t%s\t%s\n", p.Name, strings.ReplaceAll(p.Title, "\n", " "), led, strings.Join(p.Aliases, ","))
			}
			return w.Flush()
		},
	}
}

func renderCmd() *cobra.Command {
	var tf textFlags
	var out string
	var all bool
	cmd := &cobra.Command{
		Use:   "render [preset | --text message...]",
		Short: "Render status images to PNG files (no device needed)",
		Example: `  busytag render busy -o busy.png
  busytag render --all -o images/
  busytag render --text "Back at 2pm" --bg navy -o back.png`,
		RunE: func(cmd *cobra.Command, args []string) error {
			isText, _ := cmd.Flags().GetBool("text")
			switch {
			case all:
				if out == "" {
					out = "."
				}
				if err := os.MkdirAll(out, 0o755); err != nil {
					return err
				}
				for _, p := range status.Presets {
					if err := writeStatus(p, filepath.Join(out, p.Name+".png")); err != nil {
						return err
					}
				}
				return nil
			case len(args) == 0:
				return fmt.Errorf("specify a preset, --text, or --all")
			case isText:
				return writeStatus(tf.status(args), defaultOut(out, "text.png"))
			default:
				p, ok := status.Lookup(args[0])
				if !ok {
					return fmt.Errorf("unknown preset %q", args[0])
				}
				return writeStatus(p, defaultOut(out, p.Name+".png"))
			}
		},
	}
	tf.register(cmd)
	cmd.Flags().Bool("text", false, "treat arguments as custom message text")
	cmd.Flags().BoolVar(&all, "all", false, "render every preset into the -o directory")
	cmd.Flags().StringVarP(&out, "output", "o", "", "output file (or directory with --all)")
	return cmd
}

func defaultOut(out, def string) string {
	if out == "" {
		return def
	}
	return out
}

func writeStatus(s status.Status, path string) error {
	png, err := s.Render()
	if err != nil {
		return err
	}
	if err := os.WriteFile(path, png, 0o644); err != nil {
		return err
	}
	fmt.Println(path)
	return nil
}

func showCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "show <device-file>",
		Short: "Display an image already stored on the device",
		Args:  cobra.ExactArgs(1),
		RunE: withDevice(func(d *busytag.Device, args []string) error {
			return d.ShowPicture(args[0])
		}),
	}
}

func uploadCmd() *cobra.Command {
	var as string
	var show bool
	cmd := &cobra.Command{
		Use:   "upload <local-file>",
		Short: "Upload a PNG or GIF (240x280) to the device",
		Args:  cobra.ExactArgs(1),
		RunE: withDevice(func(d *busytag.Device, args []string) error {
			data, err := os.ReadFile(args[0])
			if err != nil {
				return err
			}
			name := as
			if name == "" {
				name = filepath.Base(args[0])
			}
			logf("uploading %s as %s (%d bytes)", args[0], name, len(data))
			if err := d.Upload(name, data); err != nil {
				return err
			}
			if show {
				return d.ShowPicture(name)
			}
			return nil
		}),
	}
	cmd.Flags().StringVar(&as, "as", "", "name on the device (default: base name)")
	cmd.Flags().BoolVar(&show, "show", false, "display it after uploading")
	return cmd
}

func downloadCmd() *cobra.Command {
	var out string
	cmd := &cobra.Command{
		Use:   "download <device-file>",
		Short: "Download a file from the device",
		Args:  cobra.ExactArgs(1),
		RunE: withDevice(func(d *busytag.Device, args []string) error {
			data, err := d.Download(args[0])
			if err != nil {
				return err
			}
			return os.WriteFile(defaultOut(out, args[0]), data, 0o644)
		}),
	}
	cmd.Flags().StringVarP(&out, "output", "o", "", "local path (default: same name)")
	return cmd
}

func filesCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "files",
		Short: "List files on the device",
		Args:  cobra.NoArgs,
		RunE: withDevice(func(d *busytag.Device, _ []string) error {
			files, err := d.Files()
			if err != nil {
				return err
			}
			sort.Slice(files, func(i, j int) bool { return files[i].Name < files[j].Name })
			w := tabwriter.NewWriter(os.Stdout, 0, 2, 2, ' ', tabwriter.AlignRight)
			for _, f := range files {
				fmt.Fprintf(w, "%d\t  %s\t\n", f.Size, f.Name)
			}
			w.Flush()
			if free, err := d.FreeStorage(); err == nil {
				fmt.Printf("%d bytes free\n", free)
			}
			return nil
		}),
	}
}

func rmCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "rm <device-file>...",
		Short: "Delete files from the device",
		Args:  cobra.MinimumNArgs(1),
		RunE: withDevice(func(d *busytag.Device, args []string) error {
			for _, f := range args {
				if err := d.Delete(f); err != nil {
					return fmt.Errorf("%s: %w", f, err)
				}
			}
			return nil
		}),
	}
}

func ledCmd() *cobra.Command {
	var mask int
	cmd := &cobra.Command{
		Use:   "led <color|off>",
		Short: "Set the LED bar to a solid color",
		Args:  cobra.ExactArgs(1),
		RunE: withDevice(func(d *busytag.Device, args []string) error {
			hex := "000000"
			if !strings.EqualFold(args[0], "off") {
				c, err := render.ParseColor(args[0])
				if err != nil {
					return err
				}
				// Named colors are tuned for the screen; brighten them for LEDs.
				// Explicit hex values are used as given.
				hex = render.Hex(c)
				if _, named := render.Colors[strings.ToLower(args[0])]; named {
					hex = render.Hex(render.Vivid(c))
				}
			}
			_ = d.StopPattern()
			return d.SetLEDs(mask, hex)
		}),
	}
	cmd.Flags().IntVarP(&mask, "mask", "m", busytag.AllLEDs, "LED bitmask (1-127)")

	cmd.AddCommand(&cobra.Command{
		Use:   "pattern [id]",
		Short: "Play a built-in LED animation (no id: list them)",
		Args:  cobra.MaximumNArgs(1),
		RunE: withDevice(func(d *busytag.Device, args []string) error {
			if len(args) == 0 {
				pats, err := d.BuiltinPatterns()
				if err != nil {
					return err
				}
				ids := make([]int, 0, len(pats))
				for id := range pats {
					ids = append(ids, id)
				}
				sort.Ints(ids)
				for _, id := range ids {
					fmt.Printf("%2d  %s\n", id, pats[id])
				}
				return nil
			}
			id, err := strconv.Atoi(args[0])
			if err != nil {
				return err
			}
			return d.Builtin(id)
		}),
	}, &cobra.Command{
		Use:   "stop",
		Short: "Stop the running LED pattern",
		Args:  cobra.NoArgs,
		RunE: withDevice(func(d *busytag.Device, _ []string) error {
			return d.StopPattern()
		}),
	})
	return cmd
}

func brightnessCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "brightness [1-100]",
		Short: "Get or set display brightness",
		Args:  cobra.MaximumNArgs(1),
		RunE: withDevice(func(d *busytag.Device, args []string) error {
			if len(args) == 0 {
				b, err := d.Brightness()
				if err != nil {
					return err
				}
				fmt.Println(b)
				return nil
			}
			n, err := strconv.Atoi(args[0])
			if err != nil {
				return err
			}
			return d.SetBrightness(n)
		}),
	}
}

func rawCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "raw <AT command>",
		Short: "Send a raw AT command and print the response",
		Example: `  busytag raw AT+GDPL
  busytag raw "AT+SC=7,00FF00"`,
		Args: cobra.ExactArgs(1),
		RunE: withDevice(func(d *busytag.Device, args []string) error {
			lines, err := d.ExecTimeout(args[0], 1500*time.Millisecond)
			for _, l := range lines {
				fmt.Println(l)
			}
			if err == busytag.ErrTimeout && len(lines) > 0 {
				return nil // firmware 2.x omits OK after single-value replies
			}
			return err
		}),
	}
}
