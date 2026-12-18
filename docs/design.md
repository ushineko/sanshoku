# sanshoku design

This page holds the rules that the packages in this module follow. They come
from the comments and specs in hayami's `internal/peripherals` and
`internal/cooler` and hotaru's `internal/cooler`, which carried these rules as
two copies that agreed by habit. Where the two programs disagreed, this page
records the choice and the reason.

The rules are mandatory for code in this module and recommended defaults for
a program that uses it. If a program does not follow a rule, it writes the
reason in a comment at that point.

## Contents

- [Vocabulary](#vocabulary)
- [What belongs here](#what-belongs-here)
- [The shape of a driver](#the-shape-of-a-driver)
- [Discovery](#discovery)
- [Transports](#transports)
- [Contention](#contention)
- [Errors](#errors)
- [Concurrency](#concurrency)
- [Freshness](#freshness)
- [Permissions](#permissions)
- [Testing](#testing)
- [Numbers](#numbers)
- [Public repository](#public-repository)

## Vocabulary

- **Transport**: a kernel interface the module speaks through. Four exist:
  hidraw (`/dev/hidrawN`), usbfs (`/dev/bus/usb/BBB/DDD`), L2CAP sockets and
  the BlueZ D-Bus API. sysfs hwmon is a fifth, read-only. On Windows the
  graphics kernel (D3DKMT) with the performance counters, and
  LibreHardwareMonitor's sensor tree, are read-only too (spec 018).
- **Driver**: a package that knows one vendor's protocol on one transport. It
  finds candidates and opens them. `logitech`, `razer`, `steelseries`, `apple`,
  `bluez` and `nzxt` are drivers.
- **Candidate**: a device a driver found but has not opened. It carries an
  `Identity` and knows how to open itself.
- **Device**: an open handle. It has an identity, a `Close`, and whatever
  capabilities it implements.
- **Capability**: a small interface a device may satisfy: `battery.Source`,
  `cooling.Source`, `screen.Panel`, `lighting.Canvas`, `sanshoku.Resetter`. A consumer asks for a capability with a
  type assertion. There is no capability enum.
- **Identity**: vendor, product, bus, kernel name, physical path and the
  node path. It is what a program shows the user and what the testbench keys
  its report on.
- **Reading**: a value with a time. `battery.Battery`, `cooling.Status` and
  `hwmon` temperatures are readings.

## What belongs here

This module is a first-class driver set: each driver speaks a protocol to a
kernel device node or socket itself, and nothing in it depends on another
program, daemon or library being there. It is meant to hold every driver its
upstream projects, hayami and hotaru, need. A device either one wants is added
here, with its spec and its bench run, rather than in the program, so the two
share one copy and the next consumer gets it too.

The rule of thumb is that **if direct access can reasonably be supported
without an external tool call, it is**. An external tool is the exception and
its reason is written down.

- **In**: Logitech HID++ over hidraw, Razer feature reports, SteelSeries
  rivalcfg reports and the Arctis Nova Pro base station's battery report,
  Apple AAP over L2CAP, BlueZ Battery1 over D-Bus, NZXT Kraken over hidraw
  and usbfs, hwmon by chip and label.
- **Lighting is in.** It was the standing exception, left to OpenRGB, until
  specs 024 to 031 gave every lit device hotaru drives a driver here; hotaru
  removed OpenRGB in its spec 076. What stays out is rendering effects, which
  is the consumer's (see "Lighting"), and breadth for its own sake: a driver
  is added when an upstream project needs the device.
- **Inherited subprocesses are debts, not decisions.** hayami reads the
  Kraken through `liquidctl --json status` because the Python monitor it
  replaced did; spec 005 is the direct driver and hayami adopts it in phase
  2. `headsetcontrol` was the same shape of debt for the Arctis Nova Pro on
  the desk, which answers on the SteelSeries usage page this module already
  scans; spec 006 reads its battery directly, and hayami adopts it in phase
  2. Other headsets stay a candidate, not an exclusion.
- **Out for now, with the reason**: `nvidia-smi` (NVML is a vendor library,
  not a kernel node; the hwmon path covers AMD and nouveau); `/proc/stat`,
  `/proc/meminfo`, `/proc/net/dev` and DRM busy counters (not devices, and
  the consumer reads them in a few lines).
- **Windows' host readings are in, where they are not a few lines** (spec
  018). The card through D3DKMT and the GPU Engine counters is 300 lines of
  kernel struct layouts and a counter set reduced as Task Manager reduces it;
  the processor through LibreHardwareMonitor is a tree of locale-formatted
  text matched by label. Both are `gpu` and `lhm`. `GetSystemTimes` and
  `GlobalMemoryStatusEx` are one call each and stay with the consumer, as
  `/proc/stat` does. `lhm` is the one package that makes a network request:
  a GET of an address its caller gives, loopback by default.
- The testbench's `verify` shells out to liquidctl, solaar and
  headsetcontrol to cross-check a reading. That is the only place a tool is
  called from this repository.

## Lighting

`lighting.Canvas` is a stream, not an effect engine. On the SteelSeries Apex
Pro TKL Wireless Gen 3 that is the only shape lighting has: no command was
found that changes the firmware's effect (spec 010's sweep of every bare
command, with someone watching), and a usbmon capture of SteelSeries GG
cycling its effects and presets showed GG sending nothing but 0x61 direct
frames, about eighteen a second, each acknowledged. GG renders on the host;
its brightness slider is a multiply.

So this module carries the frame, the key list, the acknowledgement and the
floor, and stops there. Effects are a product decision (a consumer's scenes,
its design system's motion) and live in the consumer, which owns the
renderer and the ticker as it owns every other poll. The bench's three
patterns exist to prove that frames show and are not exported.

Handing the lighting back is a reboot. The board holds its last frame for as
long as it is powered (five minutes measured, unchanged), and the only
command found that brings the firmware's effect back is 0x41, which
re-enumerates the keyboard. So `Release` costs the consumer its handle: the
device is `ErrGone` afterwards and is found again by a scan.

The AULA F75 is the other way round (spec 019). Its firmware takes the lights
back a moment after frames stop, so `Release` sends nothing and costs nothing,
and a still frame has to be sent again to stay. `lighting.Fading` is how a
canvas says so: its `Hold` is how long a frame lasts. The module starts no
goroutine to keep a frame up. When to send again is the consumer's clock, as
every other pace here is, and on a wireless keyboard it is the consumer that
decides whether a still scene is worth the radio traffic.

A canvas may also show less than it was given. Through its receiver the F75
takes a frame as one message of 228 bytes, a byte for each key and four
for each colour, and a second message replaces the first. So the driver merges
a frame's nearest colours until it fits, the same way every time, and exports
the number of colours that fit (`aula.ReceiverColours`). On its cable the same
keyboard takes a colour for every key. Both drivers keep the frame they last
sent, because the keyboard darkens what a frame does not name and the
interface says an unnamed light is left as it was.

The Kraken's ring and fans are a canvas too (spec 024), for a different
reason: one owner of the node. This module already holds the cooler's hidraw
node for status and the screen, and OpenRGB writing lighting to the same node
cost hotaru specs 068 and 070 and #206. The cooler holds a frame, so it is
not `Fading`. Its screen's readout re-applies the lighting the firmware
stores, so the driver commits the held frame to the cooler's buffer before it
switches the screen to the readout, and on `Release`.

The same shape covers every lit device the upstream projects use (specs 024
to 031): the Kraken, the Apex, the F75, an ASUS Aura mainboard, the Corsair
MM700, the Keychron K4 HE, the MSI RTX 4090 and the G502 X PLUS. A device
whose firmware also runs effects of its own offers them (`lighting.Onboard`,
and `lighting.Catalogue` for their numbers, speeds and colours), and a
mainboard's addressable headers take their length from the consumer
(`lighting.Zoned`), because the board cannot read it.

A device whose effects take their own colours and speed is `lighting.Tuned`
(spec 032): `SetEffectWith` sets them, checked against the catalogue by
`lighting.Fit`. A zone says its shape (a single light, a line, a ring, a grid,
or a set of lights in no order) and its parts, where the driver knows them;
an addressable header's shape is whatever is plugged in, so it is left
unknown for the consumer to ask.

A device whose effect writes go to storage that wears, the F75's flash, is
`lighting.Storing` (spec 034), and a consumer writes it only when a person
asks. Any other onboard device holds its effect in memory, and a consumer may
write it again to put back what it recorded.

A device that can be reset at its transport is `sanshoku.Resetter` (spec 048).
`Reset` closes the handle, then resets the USB device as an unplug would,
without cutting its power. Every call afterwards is `ErrGone`, and the consumer
finds the device again by scanning, as after an unplug. The Kraken is the
first: its panel can stop drawing while it accepts every frame, and only a
reset brings it back. A reset is for a person to ask for. Firmware state that
another program set, such as the Kraken's pump and fan curves, may not
survive it.

OpenRGB is not a dependency. A machine that also runs it has a second writer
on the same nodes, and two streams alternate frames: a consumer stops it, or
switches off its detectors for the devices it draws (see contention.md).

## The shape of a driver

A driver package exports three things and hides the rest.

```go
type Driver struct{ ... }                       // options, all zero-usable
func (Driver) Name() string                      // "logitech"
func (Driver) Find(ctx) ([]sanshoku.Candidate, error)
```

A candidate's `Open` returns a `sanshoku.Device`. The device type is
unexported; the consumer sees `sanshoku.Device` plus the capability
interfaces it asserts. Nothing else is exported from a driver package except
the decoders the spec names as pure functions (a decoder takes bytes and
returns a reading, so it can be table-tested without a fake).

A driver never enumerates the whole machine itself. It asks the transport
package (`hidraw.Nodes`, `bluez.Devices`) with a vendor and a predicate and
gets back nodes. The transport packages own the sysfs and D-Bus knowledge;
the drivers own the protocols.

A driver matches a device by **vendor and report-descriptor usage page**, or
by an explicit product allow-list, and never by hidraw node number. The
SteelSeries Apex changes product ID between wired and wireless; the Kraken's
node number changes at every boot.

A driver that writes to a device it has not positively identified is a bug.
SteelSeries and NZXT hold product allow-lists for this reason: the Arctis
Nova Pro exposes the same usage page as the Apex, and a Corsair PSU answered
the Kraken's status probe. A product not in the table is reported as
unsupported by name, never written to.

## Discovery

`sanshoku.Scan(ctx, drivers...)` runs every driver's `Find` and returns the
candidates in driver order. It is a pull; there is no udev monitor and no
hotplug event. A consumer scans when it wants to know what is there: hayami
on every poll, hotaru at attach with a backoff. Driver errors do not stop the
scan; they are joined and returned beside the candidates that were found.

`sanshoku/all.Drivers()` is the list of every driver in the module, for a
program that wants all of them. There is no registry and no `init`. A
program that wants two drivers names two.

A device that has gone away returns `sanshoku.ErrGone` from its methods, and
the consumer rescans. hotaru had no reconnect after the cooler was unplugged
once its owner was running; this is the fix.

## Transports

- **hidraw**: open `O_RDWR`, deadlines through `SetReadDeadline`, reports
  matched by prefix, unrelated traffic skipped. Feature reports go through
  `HIDIOCSFEATURE` and `HIDIOCGFEATURE` for devices that declare no output
  report (Razer). Every read has a deadline; a transport method with no
  timeout is a bug (hayami's Razer path had none).
- **usbfs**: claim, bulk write, release, through raw ioctls. No libusb, no
  cgo. Only the Kraken's LCD uses it.
- **L2CAP**: `SOCK_SEQPACKET`, connect with poll and `SO_ERROR`, `EINTR`
  retried with the deadline recomputed. The Bluetooth address is passed in
  written order; `x/sys` reverses it.
- **BlueZ**: the system bus `ObjectManager`. No `upower` and no BlueZ
  experimental flag. On Windows the same list comes from the device
  properties the Bluetooth stack keeps, through setupapi (spec 016).
- **hwmon**: chip name and label, never the hwmon index, which the kernel
  renumbers.

All five began on Linux. hidraw reads HID on Windows (spec 012) and the
Bluetooth device list is read there from the device tree (spec 016); the rest
find nothing off Linux.

## Contention

Other programs hold the same nodes. OpenRGB holds the Kraken's hidraw and
takes replies meant for hotaru; liquidctl and hayami's HID++ share receivers
with solaar and with the desktop's own battery applet. Each driver records
its measured defence:

- HID++ uses a software ID that is not solaar's, so replies to solaar are
  recognisable as not ours.
- The Kraken drains queued broadcasts before every ask and retries an
  exchange three times because a reply can be stolen.
- Razer treats "busy" as silence, not failure. It holds the lock Razer
  programs share around each exchange, and reads a reply as its own only when
  the transaction ID, class, command and size are the request's (spec 049).

Two consumers of this module will open the same node once hayami adopts the
Kraken driver while hotaru's service holds it. hidraw delivers every input
report to every open descriptor, so the risk is interleaved commands and
queue overflow, not a lost reply; the drain and the retry are the defence,
and spec 005's bench runs with hotaru's service up to measure it
([contention.md](contention.md) has the result).

A driver does not invent a lock against other processes. It takes a lock
other programs already share, under the name they use: the SMBus and Super
I/O mutexes (`pawnio.Lock`, spec 044), and OpenRGB's Razer mutex,
`Global\RazerLinkReadWriteGuardMutex` (spec 049). Its only lock of its own is
for a device that keeps one reply where no convention exists, so that retrying
cannot help: on Linux a Razer node is locked with `flock`, which only
programs built on this module take. Every wait is bounded, and a lock that
cannot be had is gone on without.

## Errors

Four sentinels at the root, wrapped with `%w` everywhere:

- `ErrAbsent`: nothing to find. Not an error a program shows in red.
- `ErrUnavailable`: the driver could not look, because the transport it
  needs is not there (no BlueZ). Not absence: nothing was searched. `Scan`
  returns it, where it drops `ErrAbsent`, so a program can say "no Bluetooth
  adapter" rather than "no Bluetooth device".
- `ErrGone`: the device was there and is not now. Rescan.
- `ErrUnsupported`: the device is known and this driver will not speak to it.

A driver returns partial results beside its error, joined with
`errors.Join`. Silence (a device asleep) is not an error; it is a reading
withheld, and the driver's spec says how many attempts it makes and why.

An error message never contains a Bluetooth address, a serial number or a
name the user gave a device. The repository and the bug tracker are public.

## Concurrency

A `Device` is safe for concurrent use from one process: each driver holds a
mutex around its transport. A `Device` is one handle; two `Open`s of the same
candidate are two handles and the caller keeps them apart.

No goroutines in driver packages. Reads are synchronous and the caller owns
the ticker. `context.Context` bounds every operation.

## Freshness

A driver may coalesce reads: the Kraken answers a `Status` call from a reading
less than 250 ms old rather than asking the device again, because three
consumers in hotaru (the API, the dashboard, the tray) polled it in the same
second. Errors are never cached. The freshness window is a driver option
with a documented default, not a package constant.

## Permissions

The module runs as the logged-in user. It needs the seat ACL that
`systemd-logind` applies to nodes tagged `uaccess`. `docs/udev.md` carries
the rules per vendor; a consumer ships them in its package. A missing rule
looks like `ErrAbsent` with an "opening /dev/hidrawN: permission denied"
underneath, and the testbench says so in words.

## Testing

Three layers, in the order they are trusted:

1. **The testbench** (`cmd/sanshoku-bench`) against real hardware. This is
   the integration test and the correctness oracle. `scan`, `read` and
   `verify` are read-only and run under `make bench`; writes are behind
   `screen --yes`. `verify` compares against liquidctl, solaar and
   headsetcontrol when they are on PATH, with the tolerances the specs name.
2. **Live `_test.go` files**, one per driver, that skip on `ErrAbsent`. They
   call the same code the bench does and exist so `go test` on the desk
   catches a regression without running the bench by hand.
3. **Unit tests** for the API and the decoders. The root API has one fake
   driver. Decoders are table-tested from captured bytes. A driver has one
   fake transport, carrying only the measured behaviours its spec lists
   (queued broadcasts, a stolen reply, silence, a fault code). No fake models
   a device it was not measured against.

Unit tests never open a device. `make test` passes on a machine with nothing
plugged in.

## Numbers

Every constant in a driver is a measurement from one machine, and the comment
says which behaviour set it: the Razer settle time (below 50 ms the device
returns the previous answer), the HID++ retry count (a mouse idle for 6 s
needed four attempts), the Kraken's push floor per frame size. A constant
without its measurement is a guess and is labelled one.

## Public repository

No captured traffic that carries a serial number, a Bluetooth address or a
device name the user set. Test fixtures use `AA:BB:CC:DD:EE:FF` and vendor
names. No personal paths or hostnames. Vendor and product IDs are public
facts and are fine.
