//go:build windows

package razer

import (
	"context"
	"errors"
	"time"

	"github.com/ushineko/sanshoku/hidraw"
	"github.com/ushineko/sanshoku/internal/namedmutex"
)

// lockName is OpenRGB's name for the mutex (RazerDeviceGuard.cpp). Not
// LibreHardwareMonitor's Global\RazerReadWriteGuardMutex, which guards its
// Razer fan controller alone.
const lockName = `Global\RazerLinkReadWriteGuardMutex`

// mutexGuard is the named mutex every Razer program on the machine shares.
type mutexGuard struct{}

/*
newGuard is the mutex, one for every Razer device, for a real node. A test's
stand-in gets none: a test that took the shared mutex would hold up every
Razer program on the machine that waits for it (PadForge's RazerGuard.cs makes
the same rule).
*/
func newGuard(node any) guard {
	if _, ok := node.(*hidraw.Handle); ok {
		return mutexGuard{}
	}
	return nil
}

/*
take waits for the mutex, created where it does not exist with a DACL every
account may wait on, so a service and a signed-in user share it whichever
comes first. A mutex that can be neither opened nor created is gone on
without: the reply check (spec 049 R5) is what is left.
*/
func (mutexGuard) take(_ context.Context, wait time.Duration) (func(), error) {
	release, err := namedmutex.Lock(lockName, wait, true)
	switch {
	case errors.Is(err, namedmutex.ErrTimeout):
		return nil, errLockBusy
	case err != nil:
		return func() {}, nil //nolint:nilerr // no lock to be had: go on without it (spec 049 R4)
	}
	return release, nil
}
