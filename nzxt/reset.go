package nzxt

import (
	"context"
	"fmt"
	"time"

	"github.com/ushineko/sanshoku"
)

var _ sanshoku.Resetter = (*panelDevice)(nil)

/*
Reset resets the cooler's USB device (spec 048), as unplugging it would.

Measured on a Kraken Elite V2 on 2026-11-30: after a night of panel uploads
that failed with ENOMEM, the panel took every later frame in full and drew none
of them. Drawing again, the readout and back, and closing and reopening the
handle all left it frozen. A USB reset brought it back at once.

The panel interface is released and the control channel closed before the
reset, so the device comes back with no claim left over. The screen is not
handed to the readout first: the reset does that, and a cooler being reset
because it stopped drawing may not answer. Afterwards every call wraps
sanshoku.ErrGone, the signal a consumer already rescans on.

Only a panel device has the USB path, so only it is a Resetter; on Windows,
where there is no usbfs, a Kraken is never one.
*/
func (p *panelDevice) Reset(ctx context.Context) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if _, gone := p.hid.(goneNode); gone || p.hid == nil {
		return fmt.Errorf("resetting %s: %w", p.id.Path, sanshoku.ErrGone)
	}
	if p.usb != nil {
		_ = p.usb.Close()
		p.usb = nil
	}
	_ = p.hid.Close()
	p.hid = goneNode{path: p.id.Path}
	p.at = time.Time{} // no cached reading outlives the device
	p.claim = func(string) (bulk, error) {
		return nil, fmt.Errorf("claiming the panel of %s: %w", p.id.Path, sanshoku.ErrGone)
	}
	if err := p.reset(ctx, p.usbPath); err != nil {
		return fmt.Errorf("resetting %s: %w", p.id, err)
	}
	return nil
}

/*
goneNode is the control channel of a cooler that has been reset: every write
and read is sanshoku.ErrGone, so every method that talks to the device says so
without each checking for a reset. Closing it has nothing to release.
*/
type goneNode struct{ path string }

var _ node = goneNode{}

func (g goneNode) Write([]byte) error {
	return fmt.Errorf("writing to %s after a reset: %w", g.path, sanshoku.ErrGone)
}

func (g goneNode) Read(context.Context, []byte) (int, error) {
	return 0, fmt.Errorf("reading %s after a reset: %w", g.path, sanshoku.ErrGone)
}

func (goneNode) Drain(int) {}

func (goneNode) Close() error { return nil }
