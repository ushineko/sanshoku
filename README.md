# sanshoku (三色)

[![Go Reference](https://pkg.go.dev/badge/github.com/ushineko/sanshoku.svg)](https://pkg.go.dev/github.com/ushineko/sanshoku)

**Version**: 0.8.1

Device drivers for Linux, and for HID devices on Windows, in Go, without cgo:
peripheral batteries over HID++ and vendor report protocols, AirPods over
Bluetooth, an NZXT Kraken's telemetry, LCD and lights, the lights of keyboards,
mice, mousepads, mainboards and graphics cards, and hwmon temperatures.

It is a first-class driver set. Each driver speaks to the kernel itself, and
nothing in it needs another program, daemon or library to be running. It is
the home of every driver its upstream projects need:
[hayami](https://github.com/ushineko/hayami) and
[hotaru](https://github.com/ushineko/hotaru). A device either one wants to
support is added here, with its spec and its bench run, and not in the
program.

Three colours, for the range of things under one roof.

> **Status**: every Linux driver but aula is bench-tested on real hardware:
> Logitech HID++ 1.0 and 2.0 and the G502 X PLUS's lights, Razer, SteelSeries
> keyboards and the Arctis Nova Pro Wireless, the NZXT Kraken Elite's
> telemetry, LCD and lights, the lights of an ASUS Aura mainboard, the Corsair
> MM700, the Keychron K4 HE and the MSI RTX 4090, BlueZ `Battery1`, AirPods and
> hwmon. On Windows the HID drivers read through the HID class driver: the
> Razer and AULA drivers are bench-tested there, and the other HID drivers are
> expected to work. hayami and hotaru import the module.

## Contents

- [Why](#why)
  - [Another project already does this](#another-project-already-does-this)
- [What is in it](#what-is-in-it)
- [What it does not do](#what-it-does-not-do)
- [Using it](#using-it)
- [Devices](#devices)
- [Testbench](#testbench)
- [Documentation](#documentation)
- [Development](#development)
- [Licence](#licence)
- [Changelog](#changelog)

## Why

A desktop panel that shows a mouse's battery, a cooler's coolant and a
headset's charge used to need three tools from three languages behind it:
liquidctl (Python) for the cooler, headsetcontrol (C) for the headset, a
Python interpreter started per poll for each, and the panel's own hidraw
code for the rest. Two programs by the same author carried that code as
copies. This module is the one copy: native Go, no cgo, no daemon, no
subprocess, one static binary a consumer links, and one bench that proves
every driver against the hardware.

An off-the-cuff footprint comparison, measured on the desk it was written
at (Arch, `pacman -Qi`; shared packages counted once; Python is 75 MiB
whether or not anything else needs it):

| What reads the devices | On disk | Runs as | Per poll |
|---|---|---|---|
| liquidctl + Python + PyUSB, hidapi, Pillow, docopt, colorlog | ≈ 84 MiB | a Python interpreter per call | ≈ 105 ms to start it |
| solaar + Python + GTK stack | ≈ 82 MiB before GTK | a daemon and a GTK app | one `solaar show` per poll, ≈ 3.5 s |
| headsetcontrol + hidapi | ≈ 0.9 MiB | a process per call | a fork per poll |
| sanshoku, as `sanshoku-bench`, static | 6.6 MB | in the consumer's process | one hidraw exchange, 1–80 ms |

The point is not the bytes, though 84 MiB for a temperature is a lot; it is
that a panel polling four devices every fifteen seconds was forking Python
to do it, and that two programs had to agree by hand on what the devices
say. Lighting followed (specs 024 to 031): every lit device hotaru drives is
driven here, and hotaru no longer runs OpenRGB.

### Another project already does this

Usually, yes, and [docs/credits.md](docs/credits.md) names each one. Every
protocol here was learned from a project that got there first. The module
exists anyway, for three reasons:

- **Go-native is the design goal, not an accident.** The consumers (hayami,
  hotaru) are Go programs that ship as one binary. A device read that
  needs a Python interpreter, a C library through cgo, or a daemon to be
  running is a build, packaging and deployment problem for each of them;
  a Go package that speaks to the kernel node is not. `CGO_ENABLED=0 go
  build` is the whole toolchain.
- **One copy, proved on hardware.** Two programs carried the same device
  code. Here it is written once, with a bench that runs every driver
  against the real device before a support entry says Tested.
- **Learning the protocols is part of the point.** Reading another
  project's source, capturing the vendor's own software with usbmon, and
  writing the decoder from the bytes is how this module's knowledge was
  built, and it is written down where the code is.

None of them is a dependency. A device an upstream project needs is given a
driver here, not a call out to another tool (see
[docs/design.md](docs/design.md)). The SteelSeries Apex Pro TKL Wireless Gen 3
was the first lit device to show why:

| For the Apex's lighting | What it takes | Effects |
|---|---|---|
| OpenRGB, Direct mode | the server, headless | none: per-key colour only, which is all its Apex controller offers (Direct and Onboard) |
| OpenRGB + [Effects plugin](https://gitlab.com/OpenRGBDevelopers/OpenRGBEffectsPlugin) | OpenRGB's GUI running in the desktop session, because OpenRGB 1.0 loads plugins only from its window, never under `--server`; effects configured in its UI, started and stopped by name over the SDK | about sixty, rendered by the plugin |
| sanshoku `lighting.Canvas` | the consumer's own process | whatever the consumer renders; each frame acknowledged |

The board has no firmware effect to switch to (spec 010 measured that), so
every option renders on the host. The difference is where: in a GUI
application the consumer remote-controls, or in the consumer, through a
handle it already holds for the battery. The second needs nothing else
running and keeps the effect a product decision of the program that shows it.
Every lit device since has followed it.

## What is in it

| Package | Purpose |
|---|---|
| [`sanshoku`](https://pkg.go.dev/github.com/ushineko/sanshoku) | The vocabulary: `Identity`, `Candidate`, `Device`, `Driver`, `Fallback`, `Scan`, the sentinel errors, `Capabilities`, and the `Resetter` capability. |
| [`hidraw`](https://pkg.go.dev/github.com/ushineko/sanshoku/hidraw) | HID interfaces: sysfs enumeration on Linux, the HID class driver on Windows; report-descriptor walking, report exchange with deadlines, feature reports. |
| [`usbfs`](https://pkg.go.dev/github.com/ushineko/sanshoku/usbfs) | Claim an interface, write a bulk endpoint, and reset a device, through raw usbdevfs ioctls. |
| [`hwmon`](https://pkg.go.dev/github.com/ushineko/sanshoku/hwmon) | Temperatures by chip and label; the CPU and GPU sensor tables. |
| [`gpu`](https://pkg.go.dev/github.com/ushineko/sanshoku/gpu) | A graphics card's name, temperature and load on Windows, from D3DKMT and the GPU Engine counters. |
| [`lhm`](https://pkg.go.dev/github.com/ushineko/sanshoku/lhm) | The processor's temperature on Windows, from LibreHardwareMonitor's sensor tree over loopback. |
| [`l2cap`](https://pkg.go.dev/github.com/ushineko/sanshoku/l2cap) | Bluetooth L2CAP sequenced-packet sockets with deadlines. |
| [`bluez`](https://pkg.go.dev/github.com/ushineko/sanshoku/bluez) | Connected Bluetooth devices, from the BlueZ system bus on Linux and the Bluetooth stack's device properties on Windows; the generic battery driver. |
| [`battery`](https://pkg.go.dev/github.com/ushineko/sanshoku/battery) | The battery reading and the `Source` capability. |
| [`cooling`](https://pkg.go.dev/github.com/ushineko/sanshoku/cooling) | The cooler reading and the `Source` capability. |
| [`screen`](https://pkg.go.dev/github.com/ushineko/sanshoku/screen) | The `Panel` capability for a device with a display, `Streamer` for one that takes streamed frames, and `Mover` for one that takes frames made for motion. |
| [`lighting`](https://pkg.go.dev/github.com/ushineko/sanshoku/lighting) | The `Canvas` capability for a device whose lights a program streams frames to, and `Onboard` for a device whose firmware effect has a colour of its own. |
| [`logitech`](https://pkg.go.dev/github.com/ushineko/sanshoku/logitech) | HID++ 1.0 and 2.0 batteries over hidraw, and the G502 X PLUS's lights as a canvas. |
| [`razer`](https://pkg.go.dev/github.com/ushineko/sanshoku/razer) | Battery through feature reports, including a mouse behind its dock; and lighting as canvases, the dock's and the mouse's behind it. |
| [`steelseries`](https://pkg.go.dev/github.com/ushineko/sanshoku/steelseries) | Battery over hidraw, with a product allow-list; the Apex Pro TKL Gen 3's lighting frames. |
| [`apple`](https://pkg.go.dev/github.com/ushineko/sanshoku/apple) | AirPods over the Accessory Protocol: left, right and case. |
| [`nzxt`](https://pkg.go.dev/github.com/ushineko/sanshoku/nzxt) | Kraken Elite telemetry and LCD, its ring and fans as a canvas, and its firmware effects. |
| [`corsair`](https://pkg.go.dev/github.com/ushineko/sanshoku/corsair) | The Corsair MM700 mousepad's lights as a canvas. |
| [`asus`](https://pkg.go.dev/github.com/ushineko/sanshoku/asus) | An ASUS Aura USB mainboard's lights as a canvas with zones. |
| [`gigabyte`](https://pkg.go.dev/github.com/ushineko/sanshoku/gigabyte) | A Gigabyte RGB Fusion 2 USB mainboard's lights as a canvas with zones, for boards whose layout has been measured. Linux only. |
| [`keychron`](https://pkg.go.dev/github.com/ushineko/sanshoku/keychron) | The Keychron K4 HE's keys as a canvas, over VIA. |
| [`msi`](https://pkg.go.dev/github.com/ushineko/sanshoku/msi) | The MSI RTX 4090 Suprim Liquid X's light over I2C: a colour, and the card's own effects; and an MSI mainboard's Super I/O RGB header, on Windows. |
| [`evga`](https://pkg.go.dev/github.com/ushineko/sanshoku/evga) | An EVGA Ampere graphics card's lights over I2C: each zone one colour, as a canvas. Linux only. |
| [`corsairdram`](https://pkg.go.dev/github.com/ushineko/sanshoku/corsairdram) | Corsair RGB memory modules over the chipset's SMBus, each a canvas. Linux only. |
| [`i2c`](https://pkg.go.dev/github.com/ushineko/sanshoku/i2c) | A device on an I2C adapter: the adapters with their PCI devices, and SMBus reads and writes. Linux, and Windows through PawnIO. |
| [`cpu`](https://pkg.go.dev/github.com/ushineko/sanshoku/cpu) | The processor's temperature on Windows, read directly through PawnIO (AMD Zen and Intel), labelled as LibreHardwareMonitor labels it. |
| [`pawnio`](https://pkg.go.dev/github.com/ushineko/sanshoku/pawnio) | PawnIO on Windows: its modules run by name, the SMBus and a mainboard's Super I/O chip through them, and the global mutexes programs share those buses by. |
| [`aula`](https://pkg.go.dev/github.com/ushineko/sanshoku/aula) | The AULA F75: its battery through its 2.4 GHz receiver, its lights as a canvas through the receiver or on its cable, and the colour of its own effect through the receiver. |
| [`sony`](https://pkg.go.dev/github.com/ushineko/sanshoku/sony) | A DualSense controller's battery from its input report, over USB or Bluetooth. |
| [`powersupply`](https://pkg.go.dev/github.com/ushineko/sanshoku/powersupply) | The batteries the kernel reads for HID devices, from `/sys/class/power_supply`, for a device no other driver reads: a Bluetooth gamepad BlueZ has no battery for. |
| [`support`](https://pkg.go.dev/github.com/ushineko/sanshoku/support) | The hardware support table: tested, expected, listed. |
| [`all`](https://pkg.go.dev/github.com/ushineko/sanshoku/all) | Every driver and every support entry, for a program that wants all of them. |
| [`cmd/sanshoku-bench`](https://pkg.go.dev/github.com/ushineko/sanshoku/cmd/sanshoku-bench) | The hardware testbench. |
| [`cmd/sanshoku-apidoc`](https://pkg.go.dev/github.com/ushineko/sanshoku/cmd/sanshoku-apidoc) | Writes [docs/api.md](docs/api.md), the signature index of the public packages. |
| [`internal/apidoc`](https://pkg.go.dev/github.com/ushineko/sanshoku/internal/apidoc) | The generator behind `sanshoku-apidoc` and `api_test.go`; not importable outside the module. |
| [`internal/hiddev`](https://pkg.go.dev/github.com/ushineko/sanshoku/internal/hiddev) | A kernel HID device as sysfs describes it: uevent fields, HID ID, and the key that says which physical device it is; shared by `hidraw` and `powersupply`. |
| [`internal/namedmutex`](https://pkg.go.dev/github.com/ushineko/sanshoku/internal/namedmutex) | The named global mutexes programs take turns by on Windows: the SMBus, Super I/O and Razer ones. Shared by `pawnio` and `razer`; not importable outside the module. |
| [`internal/q565`](https://pkg.go.dev/github.com/ushineko/sanshoku/internal/q565) | The Q565 image encoder (QOI for RGB565, seritools' format) behind the Kraken Elite's motion frames, and a decoder for its tests; not importable outside the module. |

## What it does not do

Render lighting effects. A driver carries frames, the device's own firmware
effects and their colours; what moves across the lights is the consumer's to
draw (see [docs/design.md](docs/design.md), "Lighting").

Chase hardware nobody upstream uses. A driver is added when hayami or hotaru
needs one, with the device on the bench; the breadth of a project like
[OpenRGB](https://openrgb.org/) is not the goal. Everything else follows the
rule in [docs/design.md](docs/design.md): if direct access can reasonably be
done without an external tool, it is. The Arctis Nova Pro
Wireless is read directly (spec 006); other headsets are a candidate for a
later spec. On Linux, NVIDIA temperature stays with `nvidia-smi`
because NVML is a vendor library, not a kernel node; on Windows the `gpu`
package reads any vendor's card from Windows itself (spec 018).

## Using it

```go
ctx := context.Background()
found, err := sanshoku.Scan(ctx, all.Drivers()...)
if err != nil {
	fmt.Println(err) // a driver failed; what the others found is still here
}
for _, c := range found {
	dev, err := c.Open(ctx)
	if err != nil {
		continue // sanshoku.IsPermission(err): the udev rule is missing
	}
	if src, ok := dev.(battery.Source); ok {
		batteries, _ := src.Batteries(ctx)
		for _, b := range batteries {
			if b.HasLevel {
				fmt.Printf("%s: %d%%\n", b.Name, b.Level)
			}
		}
	}
	_ = dev.Close()
}
```

A consumer names the drivers it wants, or takes `all.Drivers()`. A device
that has gone returns `sanshoku.ErrGone`; scan again. A permission error
means the udev rule in [docs/udev.md](docs/udev.md) is missing.

## Devices

[docs/devices.md](docs/devices.md) is generated from `all.Support()` and
has three tiers: **tested** on named hardware with the bench output in the
spec, **expected** to work because the protocol is generic and the code
path exists (run the bench on yours and report), and **listed** by ID but
not implemented. A program can ask `support` the same question at runtime;
the bench prints the tier beside every device it finds. A Windows column says
where each entry stands there, which is usually expected rather than tested.
`lighting` is a device whose lights a program draws; `onboard` is one whose
firmware also runs effects of its own.

## Testbench

`make bench` builds `sanshoku-bench` and runs `scan`, `read` and `verify`
against whatever is on the desk. All three are read-only. `verify` compares
each reading with the same device's through `liquidctl`, `solaar` and
`headsetcontrol`, whichever are on PATH.

`sanshoku-bench support` prints the support table, and `support --markdown`
prints [docs/devices.md](docs/devices.md), which is how `make generate`
writes it.

`sanshoku-bench screen --yes` is the one write: it pushes a test card to a
device's display, waits the panel's floor, and returns the display to its
readout. `screen --yes --hold D` keeps the card up for D instead (at least
the floor), so a person can look at it. `screen --yes --frame` draws a
gradient as streamed frames on a panel that takes them, sending it again
before the firmware takes the panel back; `--animate D` sends moving frames
first and prints the rate, and `--no-resend` shows the firmware's return.
`--q565` sends motion frames instead, and the card is red, green and blue
bands, top to bottom, which shows the channel order.

`sanshoku-bench light --yes` streams three patterns (steady, breathe, wave)
to every lighting canvas for `--hold` each, releases it, and prints frames
sent, acknowledged and timed out with the acknowledgement latency.
`--rate D` sets the frame interval, `--pattern`, `--color RRGGBB` and
`--only IDS` narrow the run, and `light --keys` lists the keys a frame may
address.

`sanshoku-bench reset --yes` resets every device that is a `Resetter`, then
scans until it is found again and prints how long that took. Every program
using the device sees it go. `--driver NAME` resets one driver's devices.

`sanshoku-bench host` reads the machine itself on Windows: the graphics card
through the `gpu` package, and the processor's temperature through `lhm`.
It is read-only. `--lhm URL` names LibreHardwareMonitor's address, and
`--repeat N` with `--interval D` takes more than one reading. A source that
is not there is said and is not a failure.

## Documentation

- [docs/design.md](docs/design.md): the rules the packages follow.
- [docs/devices.md](docs/devices.md): what is supported and how it was
  verified.
- [docs/udev.md](docs/udev.md): the rules a consumer ships.
- [docs/contention.md](docs/contention.md): what sharing the Kraken's and
  the Apex's nodes with OpenRGB and a second program measured.
- [docs/kraken-lighting.md](docs/kraken-lighting.md): the Kraken's lighting
  protocol, from OpenRGB and a capture of NZXT CAM.
- [docs/razer-lights.md](docs/razer-lights.md): Razer lighting by custom
  frames, from OpenRGB and the bench.
- [docs/asus-aura.md](docs/asus-aura.md): the ASUS Aura mainboard
  controller's lighting protocol, from OpenRGB and the bench.
- [docs/gigabyte-fusion2.md](docs/gigabyte-fusion2.md): the Gigabyte RGB
  Fusion 2 USB controller's lighting protocol, from OpenRGB and the bench.
- [docs/logitech-lights.md](docs/logitech-lights.md): the G502 X PLUS's
  lighting over HID++ 2.0, from OpenRGB and the bench.
- [docs/pawnio.md](docs/pawnio.md): PawnIO on Windows, its SMBus and Super
  I/O modules, from OpenRGB and the bench.
- [docs/msi-board.md](docs/msi-board.md): an MSI mainboard's Super I/O RGB
  header, from OpenRGB and the bench.
- [docs/evga-gpu.md](docs/evga-gpu.md): EVGA's Ampere cards' lighting over
  I2C, from OpenRGB and the bench.
- [docs/corsair-dram.md](docs/corsair-dram.md): Corsair RGB memory over the
  chipset's SMBus, from OpenRGB and the bench.
- [docs/msi-gpu.md](docs/msi-gpu.md): the MSI RTX 4090's lighting over
  I2C, from OpenRGB and hotaru's spike.
- [docs/keychron.md](docs/keychron.md): the Keychron K4 HE's lighting
  protocol over VIA, from OpenRGB and the bench.
- [docs/corsair-v2.md](docs/corsair-v2.md): the Corsair MM700's lighting
  protocol, from OpenRGB and the bench.
- [docs/credits.md](docs/credits.md): the projects each protocol was learned
  from, and their licences.
- [docs/api.md](docs/api.md): every exported identifier with its signature
  and first sentence, generated from the doc comments.
- `specs/`: one spec per cycle of work.

## Development

```
make setup              # install the pinned linter
make test               # unit tests and the README and API canaries; opens no device
make coverage           # the tests, with a coverage report in the browser
make lint
make build              # the testbench, CGO_ENABLED=0
make bench              # the testbench against the hardware, read-only
make generate           # docs/devices.md and docs/api.md
make check-support      # fail if docs/devices.md is stale
make check-api          # fail if docs/api.md is stale
make check-no-binaries  # fail if a binary is committed
make vuln               # govulncheck
```

No cgo. Runtime dependencies are `golang.org/x/sys` and
`github.com/godbus/dbus/v5`. Linux is where every driver runs. On Windows the
HID drivers -- Logitech, Razer, SteelSeries and the Kraken's telemetry -- run
through the HID class driver, with no vendor software and no driver of their
own (spec 012); the Windows column of [docs/devices.md](docs/devices.md) says
where each device stands there. The `gpu` and `lhm` packages read the
graphics card and the processor's temperature there (spec 018). BlueZ, AirPods, hwmon and the Kraken's screen
need Linux interfaces: there they report `sanshoku.ErrUnavailable` or an error
wrapping `errors.ErrUnsupported`, and find nothing. The module builds and its
tests pass on Windows, Linux and macOS.

## Licence

MIT. See [LICENSE](LICENSE). The protocols were learned from other people's
open-source work first; [docs/credits.md](docs/credits.md) says whose.

## Changelog

### 0.8.1 (2026-12-24)

- **Fix:** Corsair memory is found when a service starts before the user's
  seat session (spec 050, #128). `corsairdram` kept a probe whose every open
  was refused, so it never read the bus again. A bus this user may not open
  is no longer kept, and `Find` reports it as `ErrUnavailable` rather than
  `ErrAbsent`. A probe that opened the bus is still kept for the process.
- **Fix:** a Razer Mouse Dock Pro no longer resets while its battery is read
  (spec 051, #129). Its keyboard interface declares the vendor page for an
  input report, and a feature request sent there dropped the dock off the
  bus. The Razer drivers now ask only a node that declares a feature report
  too (`hidraw.HasFeature`).

### 0.8.0 (2026-12-19)

- **Fix:** a Razer battery reading no longer drops out while another program
  draws lighting to the same device. A Razer device keeps one reply, and
  hotaru's frames at 17.5 a second took every battery read's (spec 049, #126).
  - The battery and lighting drivers hold the lock Razer programs share
    around each request and its reply. On Windows that is OpenRGB's
    `Global\RazerLinkReadWriteGuardMutex`, created so that a service and a
    signed-in user can both wait on it. On Linux it is an `flock` on the
    node.
  - A frame whose lock is held for 25 ms is skipped with `hidraw.ErrSilent`.
    A battery read waits 250 ms, then is silent.
- **Changed:** a Razer reply counts as the driver's only when its transaction
  ID, class, command and size match the request. Anything else is asked again.
  A device whose every reply is another program's now returns an error
  wrapping the new `razer.ErrContended`; before, it was a "not a battery
  getter" or "refused" error (spec 049).
- **Added:** `hidraw.Handle.Lock` and `hidraw.ErrLocked` on Linux: an
  exclusive advisory lock on a node, with a bounded wait (spec 049).

### 0.7.0 (2026-11-30)

- **Added:** `sanshoku.Resetter`, a device that can be reset at its
  transport, and `usbfs.Reset`. The Kraken Elite is the first: a reset brings
  back a panel that takes frames and draws none of them. `sanshoku-bench
  reset --yes` resets and times the return (spec 048, #124).
- **Fix:** usbfs writes in 64 KiB transfers, not 1 MiB. Each transfer is one
  contiguous kernel allocation, and on a machine swapping hard a 350 KB
  dashboard frame failed with `ENOMEM` for hours. Frame times are unchanged
  (spec 048, #124).

### 0.6.2 (2026-11-21)

- **Added:** hardware effects for the MSI Super I/O header (Breathing, the
  chip's own pulse; Flashing; Color Cycle, up to eight colours) and the
  original Vengeance RGB (Breathing and Fading, up to seven colours, as
  liquidctl and Corsair Link write them): smooth, and nothing sent once set,
  where a drawn effect stepped (#122).

### 0.6.1 (2026-11-21)

- **Fix:** SMBus through PawnIO no longer sleeps a timer tick (about 15 ms)
  on every short wait: the modules' short-busy mode. A Vengeance colour takes
  78 ms, not 157, and its floor is 100 ms, not 200 (#120).
- **Fix:** `pawnio.Lock` holds the goroutine to its thread until the release.
  A Windows mutex is released only by the thread that took it, and a
  goroutine that had moved left the bus held, every other user timing out.
- **Fix:** an EVGA card's lit zones are `lighting.Zoned` zones of one light,
  under OpenRGB's names (Front Logo, End plate Logo, Back Logo, Addressable
  Header), so scenes and rules made through OpenRGB find them (#118).

### 0.6.0 (2026-11-20)

- **PawnIO on Windows** (spec 044, #110), in a new `pawnio` package: its
  modules loaded from a directory the consumer names and run by name, under
  the global mutexes LibreHardwareMonitor, HWiNFO and OpenRGB share the SMBus
  and Super I/O chip by. Package `i2c` reaches the chipset's SMBus on Windows
  through it, so `corsairdram` runs there. PawnIO and its modules are
  installed apart, and PawnIO serves Administrator processes only.
- **MSI mainboards' Super I/O RGB header** (spec 045, #107), in a new
  `msi.Board` driver: the B450 Tomahawk Max (MS-7C02) first, and the boards
  OpenRGB drives the same way. Windows only, through PawnIO.
- **The original Corsair Vengeance RGB** (spec 046, #108), in `corsairdram`:
  one light per module, found by reads only.
- `sanshoku.BusSuperIO`, a mainboard's Super I/O chip.
- **The processor's temperature without LibreHardwareMonitor** (spec 047,
  #116), in a new `cpu` package: an AMD Zen processor's Tctl through PawnIO's
  AMDFamily17 module, with Linux k10temp's offsets for Tdie, and an Intel
  processor's package temperature through IntelMSR, labelled as LHM labels
  them. The bench's `host` prints it beside LHM's.

### 0.5.0 (2026-11-20)

- **Gigabyte RGB Fusion 2 USB mainboards** (spec 039, #105), in a new
  `gigabyte` driver: each of the Z790 AORUS MASTER X's two controllers as a
  canvas with zones, its addressable headers sized by the consumer and its
  single-colour lights fixed. The controller does not report its layout, so a
  board is driven only once its layout is in the driver's table. Nothing is
  written to the board's flash or calibration. The bench lit the board's
  single-colour lights; nothing was plugged into its addressable headers.
  Linux only.
- **317 more Gigabyte boards, expected** (spec 040, #111): the boards OpenRGB
  lists on the same controller, each with the layout OpenRGB's table gives
  it. Nine boards OpenRGB lists twice with different layouts are left out.
- **EVGA Ampere graphics cards** (spec 041, #109), in a new `evga` driver: the
  card's logos and addressable header, each one colour, as a canvas over
  I2C. Release puts back what the card showed. The RTX 3080 FTW3 Ultra LHR
  first; the 59 other cards OpenRGB pairs with the same controller,
  expected. The card's save register is never written.
- **Corsair RGB memory** (spec 042, #108), in a new `corsairdram` driver:
  each module's LEDs as a canvas, by direct frames over the chipset's SMBus.
  Modules are found by reads only, and written only through the registers
  that read their device information and take frames. The Dominator
  Platinum RGB DDR5 first; eight other families, expected.
- **Breaking:** `i2c.Bus` gains `ReadByteData`, `ReadBlockData` and
  `WriteSMBusBlock`, which both drivers need; an implementation outside the
  module needs them too.
- The udev rules tag the chipset's SMBus adapters (Intel I801, AMD PIIX4).
- **Razer lighting** (spec 043, #106), in a new `razer-lights` driver beside
  the batteries: a device's lights as a canvas by custom frames, and a mouse
  behind its receiver as its own, reached through the receiver. The Mouse
  Dock Pro and the Basilisk V3 Pro behind it first; the other devices OpenRGB
  lights through the same reports, expected. Only custom frames are sent;
  nothing is stored on a device.

### 0.4.0 (2026-11-18)

- **Added**: the Kraken Elite's panel takes Q565 frames, `screen.Mover`
  (spec 038, #103). Format `08`, which NZXT CAM streams, is seritools' public
  Q565 codec: QOI for RGB565. `Move` sends a picture as one, at the device's
  20 frames a second for a fraction of a raw frame's bytes, in 16-bit colour;
  `Stream` keeps 24-bit colour for still pictures. The bench's
  `screen --yes --frame --q565` draws them.

### 0.3.0 (2026-11-18)

- **Added**: the Kraken Elite's panel takes streamed frames, `screen.Streamer`
  (spec 037, #27). A frame shows at once in full colour, with no bucket and
  no settling floor. The firmware takes the panel back 30 s after the last
  frame, so a caller sends a still picture again within `StreamHold`. The
  bench's `screen --yes --frame` draws them.

### 0.2.0 (2026-11-17)

- **Fixed**: the MM700's lighting endpoint is never left locked (spec 036,
  #99). A frame cut off between its open and its close, or another program
  holding the pad, left every later open refused until something closed it;
  a frame now always closes what it opened, and an open refused as in use is
  closed and opened again once.
- **Fixed**: a frame drawn over the Kraken's firmware effect ends it, so the
  same effect asked for again is sent rather than skipped (spec 035, #97).
  **New**: `lighting.Settings.Restart` starts an effect from its beginning
  with nothing changed, on the Kraken, the MSI card and the K4 HE.
- **New**: `lighting.Storing`, an onboard device whose effect writes go to
  storage that wears (spec 034, #95). The F75 is one; the Kraken, the MSI card
  and the K4 HE hold their effects in memory.
- **New**: every product known to share a lighting driver's protocol, as
  expected (spec 033, #90), from OpenRGB's tables: four more Aura mainboard
  controllers and the ROG Strix LC III, with the AR32 firmware's channel
  numbering; the MM700 3XL; any Keychron keyboard with Keychron RGB over VIA;
  46 more MSI cards on the RTX 4090's controller, with their effect tables;
  the Kraken 2024 Plus. The Corsair and Logitech keyboards and mice are #92 and
  #93.
- **New**: an effect's colours and speed, and a zone's shape (spec 032, #89).
  `lighting.Tuned` sets a firmware effect with all its colours and a speed,
  checked against the catalogue (`lighting.Fit`); the Kraken, the MSI card
  and the K4 HE implement it, and the K4 HE's catalogue gains its speed.
  `lighting.Zone` gains `Shape` and `Parts`, and `lighting.Effect` gains
  `Colours` and `Speed`. The Kraken is `lighting.Zoned`, Ring and Fan.
  `sanshoku-bench onboard` takes `--colours` and `--speed`.
- Docs: sanshoku is a first-class driver set that needs no other program
  running, and the home of every driver hayami and hotaru need; lighting is
  in scope, rendering effects is not (README, `docs/design.md`).
- The Keychron K4 HE's 22 own effects, as `lighting.Onboard` and
  `lighting.Catalogue` (spec 031, #86), named and numbered as OpenRGB names
  them, with the stored colour and the board's brightness. A keyboard recorded
  in one of them through OpenRGB comes back in it (hotaru spec 075).
- The Corsair MM700 is a `lighting.Zoned` canvas: Left, Right and Logo, one
  light each, as OpenRGB names its zones, so scenes written against them find
  them (hotaru spec 075).
- **New**: the G502 X PLUS's eight LEDs as a `lighting.Canvas` (spec 030,
  #79), on the `logitech` driver's node, for the first device behind it with
  per-key lighting. It takes the lights as OpenRGB does, including the
  vendor's unexplained prep, and gives them back to the onboard profile on
  `Release`. The HID++ request gains a long form, and a HID++ 2.0 error is
  now read from its code byte and matched to its request; it had been read
  from the function byte.
- **New**: the MSI RTX 4090 Suprim Liquid X's light (spec 029, #78), in a new
  `msi` driver over a new `i2c` package: its colour as a one-light
  `lighting.Canvas` (the static mode; about four colours a second at most),
  and its 17 own effects as `lighting.Onboard` and `lighting.Catalogue`,
  named and written as OpenRGB writes them. `sanshoku.BusI2C` is new. The
  udev rules give the seat the NVIDIA I2C adapters. Linux only.
- **New**: the Keychron K4 HE's keys as a `lighting.Canvas` (spec 028, #77),
  in a new `keychron` driver. The firmware takes each key's hue and saturation
  and ignores its value, so the board's one brightness follows the frame's
  brightest key, and a black key among lit ones shows white. The driver
  claims the per-key effect (23) before a frame where the keyboard runs
  another, and `Release` puts back the effect and brightness it found.
- **New**: an ASUS Aura USB mainboard's lights as a `lighting.Canvas` (spec
  027, #76), in a new `asus` driver: the ROG Maximus Z790 Hero's own light and
  its four addressable headers, named as OpenRGB names them.
- **New API**: `lighting.Zoned`, a canvas that says which lights are which
  zone and takes the length of a zone the device cannot read (an addressable
  header's strip) from the consumer, and `lighting.Zone`.
- **New**: the Corsair MM700 RGB mousepad's lights as a `lighting.Canvas`
  (spec 026, #75), in a new `corsair` driver. The pad keeps a frame, so it is
  not `Fading`. A frame sent in hardware mode is accepted and not shown, so the
  driver reads the mode before each frame and claims software mode where it
  has to. `Release` returns the pad's stored effect. The udev rules grant
  vendor `1b1c`.
- **New**: the Kraken Elite's 14 firmware effects as `lighting.Onboard`
  (spec 025, #72), at CAM's speeds and colours. The cooler reports no effect,
  so `Effect` is the one this handle set, and `lighting.ErrUnknownEffect`
  before it has set one. `lighting.Catalogue`, a new optional interface,
  describes each effect's number, speeds and colours. `sanshoku-bench
  onboard` lists the catalogue, takes `--driver`, and sets the Kraken's
  effects without the F75's block save.
- **New**: the Kraken Elite's ring and fans as a `lighting.Canvas` (spec 024,
  #70). Frames are `26 14` live writes of 512 bytes, each waiting for the
  cooler's acknowledgement, at a floor of 16 ms. The accessory list is read
  by its reply's prefix, so status traffic on the node cannot hide it (hotaru
  #206). `Release` commits the held frame to the cooler's buffer, and so
  does every switch to the screen's readout, which re-applies that buffer.
  OpenRGB's detector for the cooler goes off where this is used
  (docs/contention.md).
- **Breaking**: `screen.Panel.Floor(bytes)` is now `ImageFloor(bytes)`. A
  device with a screen and lights is both a `screen.Panel` and a
  `lighting.Canvas`, and `Canvas` has a `Floor()` of its own.
- `sanshoku-bench light` takes `--driver`, and `--readout`, which returns a
  screen to its readout on the same handle before release.
- The Kraken's firmware column reads 1.2.12, from the cooler's `11 02`
  reply. USB bcdDevice reads 01.02 and does not follow the firmware.

### 0.1.19 (2026-11-10)

- **New API**: the colour of the AULA F75's own effect (spec 023, #56).
  `lighting.Onboard` is a device whose firmware runs an effect with a colour
  it stores: `Effect` reads it, `SetEffect` chooses another by name, and
  `SetColour` changes the colour and keeps the effect. It sits beside the canvas on the receiver's device, as a second way
  to light the keyboard. The colour is in the keyboard's flash, so
  `SetColour` writes only where it differs. A colour written into the
  palette does not survive a power cycle: the keyboard loads its factory
  settings at the next power-on, effect included, and a consumer puts its
  colour back as it does for the Apex. A colour already in the effect's row
  is stored through the config block alone and survives. `sanshoku-bench
  onboard` reads the effect, saves both blocks, sets a colour and restores a
  save.
- The F75's frames are sent at most every 120 ms, not 80 ms (#68). A moving
  frame at 80 ms flickered through the receiver, because a frame at the
  message limit can take longer than 80 ms to write. At 120 ms it is smooth.

### 0.1.18 (2026-11-01)

- The udev rule matches each device itself, not a parent (#65). Matched by
  `ATTRS{idVendor}`, which udev satisfies on any ancestor, it tagged every
  device behind a Logitech, Razer, SteelSeries or NZXT hub or dock for the
  seat user; NZXT's USB rule gave raw USB access to anything behind an NZXT
  hub. A hidraw node is now matched by its HID device's name
  (`0003:<vendor>:...`), and NZXT's USB node by its own `idVendor`. A
  consumer that ships the rule should copy it again.

### 0.1.17 (2026-10-28)

- A Bluetooth gamepad whose battery only the kernel reads is found (spec 022,
  #62): an 8BitDo pad in its Switch pose, which BlueZ has no battery for. The
  new `powersupply` driver reads `/sys/class/power_supply`, as a level or,
  where the kernel has only a capacity level, as a band. It reads every HID
  device's battery the kernel has, and gives way to a driver that reads the
  same device directly.
- API, additive: `Candidate.Key` says which physical device a candidate is
  (a Bluetooth address or a USB port chain, never printed), and a driver that
  satisfies `Fallback` has its candidate dropped by `Scan` when another
  driver's has the same key. Every driver in the module now sets a key.

### 0.1.16 (2026-10-28)

- A moving picture on the Kraken's screen no longer leaves it for the
  firmware readout to make room (spec 021, #60). Placement counted the empty
  slots as images at offset 0, so each image went above the last until memory
  ran out, about every 8.5 minutes with a new image every three seconds. The
  driver then cleared memory through the readout, which on the Kraken also
  turned one ring LED green. Empty slots are now left out, and images
  alternate between the start of memory and the space after the image on
  screen. The readout clear stays for memory with no room beside that image.

### 0.1.15 (2026-10-20)

- A Logitech read that could not say which device it came from is no reading
  (spec 020, #54). When a battery answered and the device's name or type did
  not come back whole, the driver reported the battery as a device called
  `Logitech`, kind other, which a consumer keying devices by name drew as a
  second device. It is now withheld, as a silent device's read is. A device
  that answers it has no name feature is still read as `Logitech`.

### 0.1.14 (2026-10-11)

- **New API**: the AULA F75's lights (spec 019, #52). The `aula` driver's
  device is now a `lighting.Canvas`, through the 2.4 GHz receiver and, as a
  second device, on the keyboard's cable (`258a:010c`). The keyboard is asked
  its model first, because other keyboards share both ids, and only an F75 is
  drawn on. Through the receiver a frame shows at most `aula.ReceiverColours`
  (37) colours at once and a fuller one has its nearest colours merged; on the
  cable every key has its own. `lighting.Fading` is new: a canvas whose frame
  the device takes back, with `Hold` for how long it lasts. The F75's
  firmware effect returns about a second after frames stop, so a still frame
  is sent again to be kept, and `Release` sends nothing. Nothing is written
  to the keyboard's flash. The udev rules gain `258a:010c`. Bench-tested
  on Windows by both routes; not yet run against a keyboard on Linux.

### 0.1.13 (2026-10-10)

- The machine itself on Windows (spec 018). A new `gpu` package reads a
  graphics card's name, temperature and load from D3DKMT and the GPU Engine
  counters, with no vendor library and no subprocess. A new `lhm` package
  reads the processor's temperature from LibreHardwareMonitor's sensor tree,
  and says what a machine has of it when the server does not answer. Both are
  hayami's readers, moved here so hotaru can share them. `sanshoku-bench host`
  reads both.

### 0.1.12 (2026-10-09)

- DualSense batteries (spec 017, #47). A new `sony` driver reads a DualSense's
  level and charge state from its input report, over USB or Bluetooth; over
  Bluetooth it first reads feature report 0x05, as Steam and the Linux kernel
  do, which keeps the controller in its long-report mode until it reconnects.
  `battery.KindGamepad` is a new kind, from BlueZ's `input-gaming` icon, the
  Windows class of device and the Sony driver. Read on Windows over Bluetooth.

### 0.1.11 (2026-10-09)

- Bluetooth batteries are read on Windows (spec 016). `bluez.Devices` lists
  connected devices there from the properties the Bluetooth stack keeps in the
  device tree, with the level a headset reports (on the Hands-Free AG node,
  joined to the device by container) and the kind from the class of device.
  The `bluez` driver describes itself as reading on Windows. The bench masks
  the address in a Windows instance ID. Read on a Bose QC35.

### 0.1.10 (2026-10-08)

- **New**: the Basilisk Ultimate on its cable (1532:0086) is a known mouse:
  `KindMouse` and a support-table entry, Tested on Windows (spec 015, #44).
  It was read as `other`.

### 0.1.9 (2026-10-07)

- **New API**: drivers describe themselves (spec 014, #41).
  `sanshoku.Description` (`Name`, `Finds`, `Capabilities`, `Platforms`,
  `Quiet`), `Describer`, `Describe(Driver)`, `Description.On` and `Offers`;
  every driver in the module implements it, and a test holds each description
  to its support entries. A consumer can list `all.Drivers()` and word what it
  finds and what it does not with no table of its own.

- **New API**: `sanshoku.Presence`, `Presence.Add` and `sanshoku.Presencer`, a
  receiver's nodes, quiet slots and unreadable devices, moved from the
  logitech driver; `logitech.Presence` and `logitech.Presencer` are aliases of
  them. **Change**: a Logitech child node now reports no quiet slots (the
  receiver's node counts them), and `OldProtocol` names what a `TooOld`
  device speaks ("HID++ 1.0").

- **Fix**: `IsPermission` recognises Windows' `ERROR_ACCESS_DENIED` (it matches
  `fs.ErrPermission`, not `EACCES` or `EPERM`), so a device another program
  holds unshared reads as not permitted instead of silent (#39).

### 0.1.8 (2026-10-07)

- `aula`: the AULA F75's battery through its 2.4 GHz receiver (spec 013):
  report 0x13, command 0x4A, the level and the power state in one reply. On
  its cable the receiver pins the level at 100, which is read as charging
  with no level. An unanswered question is asked once more, because a
  keyboard just switched to the receiver misses the first. Tested on Windows;
  Expected on Linux until a bench there reads it. The udev rules gain vendor
  3554.

- HID devices are read on Windows (spec 012). `hidraw` gains a Windows
  backend: one `Node` per USB interface, its top-level collections put back
  together; a write goes to the collection that declares its report ID, a read
  takes the first report from any of them, and feature reports go overlapped,
  with a deadline, to the collection that has them, even one opened with no
  access. `Node.Reports` lists what a node declares on both platforms, and
  `UsagePage` and `HasReportID` read it where there is no descriptor. Read on
  a desk with no vendor software: a Basilisk Ultimate through its dongle.

- Logitech: where the system gives a device paired to a receiver no node of
  its own (`hidraw.SplitsReceivers`, false off Linux), a HID++ 1.0 device is
  read on the receiver's node and named from its pairing register. Linux is
  unchanged.

- `bluez.Devices`, and with it the `bluez` and `apple` drivers, reports
  `ErrNoBlueZ` off Linux without dialling: on Windows godbus tried a TCP
  session bus on every scan.

- `support.Entry.Windows` says where an entry stands on Windows, and
  docs/devices.md has a Windows column. A Bluetooth audio transmitter that
  runs its own Bluetooth (UGREEN BT701) is recorded as out of scope, with what
  was measured.

### 0.1.7 (2026-10-01)

- The module builds off Linux (spec 011). `hidraw` feature reports, `l2cap`
  and `usbfs` have a stand-in for other platforms that returns an error
  wrapping `errors.ErrUnsupported`; `l2cap.ParseAddress` is portable. hayami
  could not be built for Windows at all before this, although every package it
  reads through sanshoku only needs to report "nothing found" there.

- hidraw nodes and usbfs paths are joined with `path`, not `path/filepath`: a
  device path is a Linux path whatever the host, and on Windows it read
  `\dev\hidraw12`.
### 0.1.6 (2026-10-01)

- **Fix**: the `steelseries` driver asks a keyboard or mouse the battery
  form it last answered first, up to three times, before trying the other.
  Through the Apex's receiver, with lighting frames streaming from another
  program, one wireless battery reply in five to one in two was lost, so a
  poll came back empty; twenty reads now give twenty readings. A read
  through the receiver also no longer spends 300 ms on the wired form it
  never answers (#31).

### 0.1.5 (2026-10-01)

- **New API**: package `lighting` with the `Canvas` capability (`Keys`,
  `Frame`, `Release`, `Floor`) and `ErrNoCanvas`; `Capabilities` reports
  `"lighting"`. The `steelseries` driver's Apex Pro TKL Wireless Gen 3
  (1038:1644 and 1038:1646) satisfies it by streaming the 0x61 direct frames
  SteelSeries GG was captured sending: 85 keys, a floor of 16 ms, each
  frame acknowledged. Its `Release` reboots the keyboard (0x41), the one
  way found to give the lighting back to the firmware, so the device is
  `ErrGone` afterwards. `sanshoku-bench light --yes` and `light --keys`.
  Spec 010.

- README: a "Why" with the footprint of the tools this module replaces,
  measured on the desk.

- `docs/credits.md`: the projects each protocol was learned from (liquidctl,
  HeadsetControl, Solaar, OpenRazer, rivalcfg, LibrePods, the kernel) with
  their licences, and what each taught this module.

### 0.1.4 (2026-09-30)

- **Fix**: the `steelseries` driver drains a held handle before every ask.
  hidraw copies every input report to every open handle, other programs'
  replies included, so a handle held across polls read the oldest queued
  report and froze at the state the headset had when the handle was opened
  (#24).

### 0.1.3 (2026-09-30)

- The Bluetooth live tests skip when BlueZ is unavailable, as they did when
  that was absence; CI on a runner without BlueZ failed instead.

- AirPods Pro over the accessory protocol are Tested: left and right read on
  the desk, which closes spec 004.

- **Visible to consumers**: battery names from the `logitech`, `razer` and
  `steelseries` drivers no longer start with the vendor.
  `battery.Product(vendor, name)` drops a leading vendor word (and a
  corporate suffix after it), so the Arctis reads "Arctis Nova Pro
  Wireless" and a K800 "K800"; a HID++ 2.0 name such as "G502 X PLUS" is
  unchanged. A consumer that keys anything by `Battery.Name` (hayami's
  last-reading memory) sees each such device under its new name once.
  `Identity.Name`, the support table and error messages are unchanged
  (spec 009, issue #22).

### 0.1.2 (2026-09-30)

- `hidraw` undoubles a vendor that carries a corporate suffix: "NZXT, Inc.
  NZXT Kraken Elite V2" reads as "NZXT Kraken Elite V2" (hotaru spec 059).

### 0.1.1 (2026-09-29)

- `sanshoku.ErrUnavailable`: a driver that could not look because its
  transport is missing. `bluez.ErrNoBlueZ` wraps it instead of `ErrAbsent`,
  so `Scan` reports it and hayami can say "no Bluetooth adapter" (hayami
  spec 020 found `Scan` was hiding it).

- Spec 008, a README and API reference that cannot drift (issue #16):
  `readme_test.go` fails when a package or command has no row in the
  "What is in it" table, a documented `make` target is missing from the
  Development block, a page in `docs/` is not linked, or the **Version**
  line is not the newest changelog heading. The "Using it" block is now
  the body of `Example` in `example_test.go`, so it compiles.
  `cmd/sanshoku-apidoc` writes [docs/api.md](docs/api.md), a signature
  index of the public packages from their doc comments; `make generate`
  writes it, `make check-api` and CI fail on a stale page, and `api_test.go`
  fails on the same diff and on any exported identifier without a doc
  comment. The Testbench section now covers `support --markdown` and
  `screen --yes --hold D`.

### 0.1.0 (2026-09-29)

- Spec 007, a paired child node knows its own index: new
  `hidraw.PairedIndex` returns the `:N` of a paired child's `HID_PHYS`, and
  `PairedChild` is its `ok` (it no longer accepts an index of 0 or above 6).
  The `logitech` driver probes a child node at its own index only, so a
  silent index behind a Unifying receiver is asked once rather than on all
  seven probes (issue #11).
- `sanshoku-bench read` prints "off" rather than a state beside a battery
  reading that has neither a level nor a band.

- Spec 006, Arctis Nova Pro Wireless battery, direct: the `steelseries`
  driver reads the headset through its base station (1038:12e5, and 12e0 by
  protocol) with HeadsetControl's `06 b0` report, matched on its echo, and
  sends it nothing else. New exported `steelseries.DecodeNovaPro`. A headset
  that is switched off is a reading with no level, not an error. The entry
  is Tested; `sanshoku-bench verify` compares the level and status with
  `headsetcontrol -o json`.
- Bench runs on two more machines promote the Razer Mouse Dock Pro, the
  Basilisk Ultimate dongle, the SteelSeries Apex Pro TKL Wireless Gen 3 and
  the Logitech K800 via Unifying to Tested; spec 003 is complete.
- `make lint` keeps its cache under the checkout, so git worktrees stop
  reporting findings against each other's deleted files.

- Spec 004, Bluetooth batteries: the `l2cap` transport, the `bluez`
  transport and driver, and the `apple` driver, ported from hayami's
  `internal/peripherals`. `l2cap.Dial` connects a sequenced-packet socket
  non-blocking with the address in written order (x/sys reverses it), awaits
  `EINPROGRESS` with `poll` and `SO_ERROR`, and retries `EINTR` with the
  deadline recomputed; `Conn` has `Send`, `Receive(ctx)` and `Close`, and
  `ParseAddress` reads a printed address. `bluez.Devices` lists connected
  devices from the system bus's ObjectManager, with the vendor and product
  from the Modalias, and reports an unreachable bus as `ErrNoBlueZ`, which
  wraps `ErrAbsent`. `bluez.Driver` reads `Battery1` for every connected
  device with a level except Apple audio; `apple.Driver` reads left, right
  and case over the Accessory Protocol on PSM 0x1001 and falls back to
  `Battery1`. Exports `bluez.Device`, `bluez.Devices`, `bluez.ErrNoBlueZ`,
  `apple.DecodeBattery`, `apple.ErrNoBatteryPacket`, both `Driver`s and
  `Support`s. A Bluetooth candidate's address is in `Identity.Phys` and in
  no error message; the bench masks it in the D-Bus object path it prints.
  `support.Lookup` gains a fourth rule: an entry with no vendor and no chips
  covers every candidate of its driver. `all.Drivers()` includes both; the
  `Battery1` path is Tested on a Sony WH-1000XM6 (hayami never verified it),
  and AirPods are Expected. Adds `github.com/godbus/dbus/v5` v5.2.2.
- `sanshoku-bench screen --hold D` keeps the test card on the panel for D (at
  least its floor), so a person can look at it.

- Spec 005, NZXT Kraken: the `nzxt` driver, ported from hotaru's
  `internal/cooler`. Coolant, pump and fan over hidraw (`74 01` → `75 01`,
  drained before every question, twelve reports per search, three attempts),
  with an allow-list of one product, the Kraken Elite (1e71:3012), and a
  status probe at `Open` that reports a node which does not answer as
  `ErrAbsent`. Reads coalesce within `Driver.Freshness` (250 ms); errors are
  never cached. The 640×640 LCD over the usbfs bulk endpoint, claimed on the
  first panel call: GIF only, fitted to the panel, placed with liquidctl's
  bucket algorithm, double-buffered, and returned to the firmware readout on
  `Close`. Exports `Driver`, `Support`, `Known`, `Model`, `Size` and
  `DecodeStatus`. `screen` gains `ErrNoPanel`. `sanshoku-bench screen --yes`
  pushes a test card, waits the panel's floor, and restores the readout.
  `all.Drivers()` includes it; the Kraken Elite is Tested.
  `docs/contention.md` records the three bench runs.
- `sanshoku-bench` treats a device a driver recognised and refused
  (`ErrUnsupported`) as a state, "unsupported", not a failure: `read` exits
  0 on it and `scan` shows it in the capabilities column. The Arctis Nova Pro
  Wireless has a Listed entry so the table names it.

- Spec 003, Razer and SteelSeries batteries: the `razer` and `steelseries`
  drivers, ported from hayami. `razer` reads a battery through feature
  reports on the node declaring usage page 0xFF00 or 0xFF01, including a
  mouse behind a Mouse Dock Pro through its RF relay: the checksum is
  verified, the transaction ID is searched in OpenRazer's order and
  remembered, and busy, timeout and not-supported are silence. `steelseries`
  reads the 0x92 command, then 0xD2, on usage page 0xFFC0, and only for
  products in its allow-list; any other product (the Arctis Nova Pro among
  them) and the listed legacy Rival family are candidates whose `Open`
  returns `ErrUnsupported` with the device's name, never written to. This
  replaces hayami's `Unsupported()` side channel. Exports `Driver`, `Support`
  and `razer.Decode`, `steelseries.DecodeModern`. `all.Drivers()` includes
  both; every entry is Expected or Listed until a bench run reads the Mouse
  Dock Pro and the Apex.
- Spec 002, Logitech HID++ batteries: the `logitech` driver, ported from
  hayami. One `Device` per HID++ hidraw node, held open; HID++ 2.0 features
  0x1004 and 0x1000 with the name and kind from 0x0005, HID++ 1.0 registers
  0x0D and 0x07 on a paired device's own node, both error forms, a software
  ID that is never solaar's, five attempts on silence. Exports `Driver`,
  `Support`, `DecodeUnifiedBattery`, `DecodeBatteryStatus`, `Presence` and
  `Presencer`. `all.Drivers()` includes it; the G502 X PLUS via Lightspeed is
  Tested, the K800 via Unifying and the two protocol families are Expected.
- `hidraw`, from the first driver to use it: **breaking**, `Exchange` takes a
  `ReportDevice` (`Write`, `Read` with a context), which `*Handle` satisfies,
  instead of `*Handle`. An exchange that runs out of time, on its own
  two-second bound or the caller's deadline, returns an error wrapping the
  new `ErrSilent` and `context.DeadlineExceeded` both; a cancelled context is
  the caller's error. `BusUSB` and `BusBluetooth` name `Node.Bus`'s values.
  `sanshoku-bench read` prints a HID++ node's Presence beside a withheld
  reading.
- Spec 001, the library foundation: the root vocabulary (`Identity`,
  `Candidate`, `Device`, `Driver`, `Scan`, `ErrAbsent`, `ErrGone`,
  `ErrUnsupported`, `IsPermission`, `Capabilities`); `hidraw` (sysfs
  enumeration by vendor and descriptor, the item walker, report exchange with
  deadlines, feature-report ioctls); `usbfs` (claim and bulk write);
  `hwmon` (sensors by chip and label, the CPU and GPU tables, a scan-only
  driver); the `battery`, `cooling` and `screen` capability types; the
  `support` table and `all`; `sanshoku-bench` with `scan`, `read`, `verify`,
  `support` and `screen`. `docs/devices.md` is now generated and CI checks it.
- Specs 001 to 005 and the module skeleton: vocabulary, transports, five
  drivers, the testbench. No implementation yet.
