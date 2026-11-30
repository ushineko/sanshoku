package nzxt

import (
	"context"
	"errors"
	"image/color"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ushineko/sanshoku"
	"github.com/ushineko/sanshoku/cooling"
	"github.com/ushineko/sanshoku/screen"
)

/*
A reset releases the panel's claim and closes the control channel before it
resets the USB device, so the device comes back with nothing left claimed
(spec 048, R2.1). The reset goes to the USB node, not the hidraw node.
*/
func TestAResetLetsGoBeforeItResets(t *testing.T) {
	f, r := newFake(), &recorder{}
	p := withPanel(f, r)
	require.NoError(t, p.Readout(context.Background()), "claim the panel first")

	var path string
	var released, closed bool
	p.reset = func(_ context.Context, at string) error {
		path, released, closed = at, r.closed, f.closed
		return nil
	}

	require.NoError(t, p.Reset(context.Background()))

	assert.Equal(t, krakenNode.USBPath, path)
	assert.True(t, released, "the panel was still claimed at the reset")
	assert.True(t, closed, "the control channel was still open at the reset")
}

// After a reset every call is sanshoku.ErrGone (R2.2), the signal a consumer
// rescans on, and a second reset says the same rather than resetting again.
func TestAfterAResetEveryCallIsGone(t *testing.T) {
	p := withFrames(newFake(), &recorder{})
	resets := 0
	p.reset = func(context.Context, string) error { resets++; return nil }
	ctx := context.Background()
	_, err := p.Status(ctx)
	require.NoError(t, err, "a reading before the reset, so one is cached")

	require.NoError(t, p.Reset(ctx))

	_, err = p.Status(ctx)
	require.ErrorIs(t, err, sanshoku.ErrGone, "status")
	require.ErrorIs(t, p.Readout(ctx), sanshoku.ErrGone, "readout")
	require.ErrorIs(t, p.Stream(ctx, solid(640, 640, color.RGBA{R: 255, A: 255})), sanshoku.ErrGone, "a frame")
	require.ErrorIs(t, p.Reset(ctx), sanshoku.ErrGone, "a second reset")
	assert.Equal(t, 1, resets)
	assert.NoError(t, p.Close(), "closing after a reset")
}

// A reset the kernel refuses is reported, and the handle is gone all the same:
// it was closed before the reset was asked for.
func TestARefusedResetIsReportedAndTheHandleIsGone(t *testing.T) {
	p := withPanel(newFake(), &recorder{})
	p.reset = func(context.Context, string) error { return errors.New("operation not permitted") }

	err := p.Reset(context.Background())

	require.ErrorContains(t, err, "operation not permitted")
	_, err = p.Status(context.Background())
	assert.ErrorIs(t, err, sanshoku.ErrGone)
}

// Every Kraken that offers a panel offers a reset, framed or not.
var (
	_ sanshoku.Resetter = (*framePanel)(nil)
	_ screen.Panel      = (*framePanel)(nil)
	_ cooling.Source    = (*panelDevice)(nil)
)
