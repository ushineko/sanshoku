package sanshoku

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"syscall"

	"github.com/ushineko/sanshoku/battery"
	"github.com/ushineko/sanshoku/cooling"
	"github.com/ushineko/sanshoku/lighting"
	"github.com/ushineko/sanshoku/screen"
)

// Bus is the kind of connection a device is found on.
type Bus int

// The buses a driver in this module reports. The zero value is none of them.
const (
	// BusUSB is a device on USB, including one behind a USB receiver.
	BusUSB Bus = iota + 1
	// BusBluetooth is a device on Bluetooth, classic or LE.
	BusBluetooth
	// BusHwmon is a kernel sensor chip under /sys/class/hwmon, which has no
	// bus of its own a program can talk to.
	BusHwmon
	// BusI2C is a device on an I2C adapter, a graphics card's lighting
	// controller (spec 029).
	BusI2C
	// BusSuperIO is a mainboard's Super I/O chip, reached through its
	// configuration ports (spec 045).
	BusSuperIO
)

// String names a bus for the testbench and a consumer's diagnostics.
func (b Bus) String() string {
	switch b {
	case BusUSB:
		return "usb"
	case BusBluetooth:
		return "bluetooth"
	case BusHwmon:
		return "hwmon"
	case BusI2C:
		return "i2c"
	case BusSuperIO:
		return "superio"
	default:
		return "unknown"
	}
}

/*
Identity is what a program shows the user about a device and what the
testbench keys its report on.

Name is the kernel's HID_NAME with a doubled vendor word dropped ("Razer Razer
Mouse Dock Pro" reads as "Razer Mouse Dock Pro"), or the BlueZ alias, or the
hwmon chip name. Phys is the kernel's physical path, which for a Bluetooth
device carries an address: it is kept for matching and never printed.
*/
type Identity struct {
	Vendor  uint16
	Product uint16
	Bus     Bus
	Name    string
	Phys    string
	Path    string
}

// String is `Name (vvvv:pppp)`, the form a person reads.
func (i Identity) String() string {
	return fmt.Sprintf("%s (%04x:%04x)", i.Name, i.Vendor, i.Product)
}

// Candidate is a device a driver found and has not opened.
type Candidate struct {
	Identity

	// Driver is the Name of the driver that found it.
	Driver string

	// Open opens the device. The caller closes what it returns.
	Open func(context.Context) (Device, error)

	// Key says which physical device this is, so Scan can tell that two
	// drivers found the same one (spec 022): "bt:" and the device's address,
	// or "usb:" and the port chain of the USB device. Empty where the driver
	// cannot tell. It is compared only within one Scan, because a port chain
	// moves with the cable, and it carries an address, so it is never printed.
	Key string
}

/*
Device is an open handle on one device.

What else it can do is asked with a type assertion against a capability:
battery.Source, cooling.Source, screen.Panel, lighting.Canvas, lighting.Onboard, Resetter. There is no capability enum.
A Device is safe for concurrent use from one process; two Opens of the same
candidate are two handles and the caller keeps them apart.
*/
type Device interface {
	Identity() Identity
	Close() error
}

/*
Resetter is a device that can be reset at its transport, as unplugging it and
plugging it back in would (spec 048).

Reset closes the handle first. Afterwards every call on it wraps ErrGone, and
Scan finds the device again once it has come back; waiting for that is the
caller's, as for an unplug. A device whose transport cannot be reset from
here does not implement it, so the type assertion fails rather than the call.
*/
type Resetter interface {
	Reset(ctx context.Context) error
}

// Driver knows one vendor's protocol on one transport and finds the devices
// that speak it. Find opens nothing.
type Driver interface {
	Name() string
	Find(context.Context) ([]Candidate, error)
}

// The sentinels every driver wraps with %w. See docs/design.md, "Errors".
var (
	// ErrAbsent is nothing to find. Not an error a program shows in red.
	ErrAbsent = errors.New("absent")
	// ErrUnavailable is a driver that could not look: the transport it needs
	// is not there (no BlueZ on the bus). It is not absence, because nothing
	// was searched, and Scan returns it so a program can say which it was.
	ErrUnavailable = errors.New("unavailable")
	// ErrGone is a device that was there and is not now. Rescan.
	ErrGone = errors.New("device gone")
	// ErrUnsupported is a device the driver recognises and will not speak to.
	ErrUnsupported = errors.New("unsupported device")
)

/*
Fallback is a driver whose devices other drivers may also read, and read
better: the kernel's battery for a device a vendor driver speaks to directly.
Spec 022.

Scan drops a fallback's candidate when a driver that is not a fallback found a
candidate with the same Key in the same scan.
*/
type Fallback interface {
	Driver
	// Fallback marks the driver; it does nothing.
	Fallback()
}

/*
Scan runs each driver's Find in order and returns every candidate found.

It is a pull: there is no udev monitor and no hotplug event, and a consumer
scans when it wants to know what is there. A driver's error does not stop the
scan; errors are joined and returned beside the candidates the other drivers
found. ErrAbsent is not joined, because absence is not an error. Scan opens
nothing.

A Fallback driver's candidate is left out when another driver's has the same
Key: one device is listed once, by the driver that reads it directly. A
candidate with no Key is never left out and leaves nothing out.
*/
func Scan(ctx context.Context, drivers ...Driver) ([]Candidate, error) {
	var (
		found    []Candidate
		fallback []bool
		errs     []error
	)
	for _, d := range drivers {
		if err := ctx.Err(); err != nil {
			errs = append(errs, err)
			break
		}
		cands, err := d.Find(ctx)
		_, fb := d.(Fallback)
		for _, c := range cands {
			found = append(found, c)
			fallback = append(fallback, fb)
		}
		if err != nil && !errors.Is(err, ErrAbsent) {
			errs = append(errs, fmt.Errorf("%s: %w", d.Name(), err))
		}
	}
	return withoutSuperseded(found, fallback), errors.Join(errs...)
}

// withoutSuperseded drops each candidate marked fallback whose Key a candidate
// not so marked also has. fallback runs beside found.
func withoutSuperseded(found []Candidate, fallback []bool) []Candidate {
	direct := map[string]bool{}
	for i, c := range found {
		if !fallback[i] && c.Key != "" {
			direct[c.Key] = true
		}
	}
	out := found[:0:0]
	for i, c := range found {
		if fallback[i] && direct[c.Key] {
			continue
		}
		out = append(out, c)
	}
	return out
}

/*
IsPermission reports a refusal to open anywhere in err's chain: EACCES or EPERM
on Linux, ERROR_ACCESS_DENIED on Windows (which matches fs.ErrPermission and
neither errno, #39).

A node the user may not open is found and cannot be opened, which looks like
absence unless someone says otherwise; this is how a consumer says "install
the udev rule" (docs/udev.md) instead, or on Windows that another program
holds the device without sharing it.
*/
func IsPermission(err error) bool {
	return errors.Is(err, fs.ErrPermission) || errors.Is(err, syscall.EACCES) || errors.Is(err, syscall.EPERM)
}

// Capabilities names the capability interfaces a device satisfies, in a fixed
// order: "battery", "cooling", "screen", "lighting", "onboard", "reset". For the testbench and a consumer's
// diagnostics; a program that wants to use a capability asserts it.
func Capabilities(d Device) []string {
	var names []string
	if _, ok := d.(battery.Source); ok {
		names = append(names, "battery")
	}
	if _, ok := d.(cooling.Source); ok {
		names = append(names, "cooling")
	}
	if _, ok := d.(screen.Panel); ok {
		names = append(names, "screen")
	}
	if _, ok := d.(lighting.Canvas); ok {
		names = append(names, "lighting")
	}
	if _, ok := d.(lighting.Onboard); ok {
		names = append(names, "onboard")
	}
	if _, ok := d.(Resetter); ok {
		names = append(names, "reset")
	}
	return names
}
