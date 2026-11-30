//go:build !linux

package usbfs

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
)

// Off Linux there is no usbfs, so a reset is unsupported rather than a failure.
func TestResetIsUnsupportedOffLinux(t *testing.T) {
	err := Reset(context.Background(), "/dev/bus/usb/001/013")
	assert.True(t, errors.Is(err, errors.ErrUnsupported))
}
