/*
sanshoku-bench is the hardware testbench: the module's integration test and
its correctness oracle. scan, read, verify, host and onboard without --yes are
read-only; screen --yes, light --yes, onboard --yes and reset --yes are the writes; support
prints the support table. Spec 001 R7.

Output never carries a Bluetooth address or a serial number: a device prints
as its kernel name and vendor:product, and its node path.
*/
package main

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/signal"

	"github.com/ushineko/sanshoku/pawnio"
)

const usage = `usage: sanshoku-bench <verb> [flags]

  scan                 list every device the drivers find, with capabilities and tier
  read                 open every device and take every read-only reading
                       --json  --driver NAME  --repeat N  --interval D
  verify               cross-check readings against liquidctl, solaar and headsetcontrol when on PATH
  support              print the support table; --markdown prints docs/devices.md
  screen --yes         push a test image to a screen and return it to its readout
                       --hold D; --frame draws streamed frames instead, held by
                       resending (--animate D, --no-resend, --q565 for motion frames)
  light --yes          stream steady, breathe and wave to every lighting canvas and release it
                       (--driver restricts it to one driver; --readout returns a
                       screen to its readout on the same handle before release;
                       --zone NAME=N gives a resizable zone its lights)
                       --hold D  --rate D  --pattern P  --color RRGGBB  --only IDS
  light --keys         list each lighting canvas's keys
  onboard              print the firmware effect, its colour and the effects on every device that runs one
                       --save FILE  saves the device's blocks; --effect NAME, --colour RRGGBB
                       and --restore FILE, with --yes, write its flash, saving first
  host                 read the graphics card and, through LibreHardwareMonitor, the CPU temperature (Windows)
                       --lhm URL  --repeat N  --interval D
  reset --yes          reset every device that can be reset, and time its return
                       --driver NAME

On Windows, SANSHOKU_PAWNIO_MODULES names the directory PawnIO's module blobs
are read from (SmbusPIIX4.bin, LpcIO.bin); the default is the bench's own.
`

func main() {
	pawnio.ModuleDir = os.Getenv("SANSHOKU_PAWNIO_MODULES")
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	code := run(ctx, os.Args[1:], os.Stdout, os.Stderr)
	stop()
	os.Exit(code)
}

// run dispatches a verb and returns the exit status: 0 on success, 1 on a
// failure or disagreement, 2 on a usage error.
func run(ctx context.Context, args []string, out, errOut io.Writer) int {
	if len(args) == 0 {
		write(errOut, usage)
		return 2
	}
	verb, rest := args[0], args[1:]
	switch verb {
	case "scan":
		return scan(ctx, rest, out, errOut)
	case "read":
		return read(ctx, rest, out, errOut)
	case "verify":
		return verify(ctx, rest, out, errOut)
	case "support":
		return supportTable(rest, out, errOut)
	case "screen":
		return screenPush(ctx, rest, out, errOut)
	case "light":
		return light(ctx, rest, out, errOut)
	case "onboard":
		return onboard(ctx, rest, out, errOut)
	case "host":
		return host(ctx, rest, out, errOut)
	case "reset":
		return reset(ctx, rest, out, errOut)
	case "help", "-h", "--help":
		write(out, usage)
		return 0
	default:
		writef(errOut, "sanshoku-bench: unknown verb %q\n\n%s", verb, usage)
		return 2
	}
}

// writef, writeln and write print to the terminal. A failed write to a
// terminal has nowhere better to be reported, so its error is dropped here
// once rather than at every call.
func writef(w io.Writer, format string, a ...any) { _, _ = fmt.Fprintf(w, format, a...) }
func writeln(w io.Writer, a ...any)               { _, _ = fmt.Fprintln(w, a...) }
func write(w io.Writer, a ...any)                 { _, _ = fmt.Fprint(w, a...) }
