//go:build linux

package usbfs

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

/*
A dashboard frame of the size that failed on 2026-11-30 goes as 64 KiB
transfers with a short last one (spec 048), each a whole number of the Kraken's
1024-byte packets but the last.
*/
func TestAFrameGoesIn64KiBTransfers(t *testing.T) {
	data := make([]byte, 350_000)
	for i := range data {
		data[i] = byte(i)
	}
	var lengths []int
	var joined []byte

	err := pieces(data, chunk, func(p []byte) error {
		lengths = append(lengths, len(p))
		joined = append(joined, p...)
		return nil
	})

	require.NoError(t, err)
	assert.Equal(t, []int{65536, 65536, 65536, 65536, 65536, 22320}, lengths)
	assert.Equal(t, data, joined, "the pieces are the data, in order")
	assert.Zero(t, chunk%1024, "a chunk boundary falls inside a packet")
}

// A failed transfer stops the write: the rest of a frame after a hole is not
// the frame.
func TestAFailedTransferStopsTheWrite(t *testing.T) {
	sent := 0
	err := pieces(make([]byte, 3*chunk), chunk, func([]byte) error {
		sent++
		if sent == 2 {
			return errors.New("cannot allocate memory")
		}
		return nil
	})
	require.ErrorContains(t, err, "cannot allocate memory")
	assert.Equal(t, 2, sent)
}

// Nothing to send is no transfer at all.
func TestNothingIsNoTransfer(t *testing.T) {
	err := pieces(nil, chunk, func([]byte) error { t.Fatal("a transfer of nothing"); return nil })
	assert.NoError(t, err)
}

// A reset of a node that is not there says which, without an ioctl.
func TestAResetOfAMissingNodeNamesIt(t *testing.T) {
	err := Reset(context.Background(), "/dev/bus/usb/999/999")
	require.Error(t, err)
	assert.ErrorContains(t, err, "/dev/bus/usb/999/999")
}
