//go:build linux

package hidraw

import (
	"context"
	"errors"
	"fmt"
	"time"

	"golang.org/x/sys/unix"
)

// lockPoll is how often a held node is tried again. A Razer exchange holds it
// for about 70 ms (spec 049), so a few milliseconds' lateness is nothing.
const lockPoll = 2 * time.Millisecond

/*
Lock takes an exclusive advisory lock (flock) on the node, waiting at most
wait or until ctx ends, and returns the function that releases it.

It is how programs built on this module take turns on a device whose
exchanges are a request and a reply the device keeps one of: a Razer node
(spec 049). The lock belongs to this open handle, so two handles on the same
node exclude each other, in one process or in two. Linux has no convention
for this between programs, so only programs that take this lock take turns
by it.

A wait that runs out is ErrLocked; a context that ends is the context's error.
*/
func (h *Handle) Lock(ctx context.Context, wait time.Duration) (func(), error) {
	fd := int(h.w.Fd()) //nolint:gosec // a descriptor fits an int
	deadline := time.Now().Add(wait)
	for {
		err := unix.Flock(fd, unix.LOCK_EX|unix.LOCK_NB)
		if err == nil {
			return func() { _ = unix.Flock(fd, unix.LOCK_UN) }, nil
		}
		if !errors.Is(err, unix.EWOULDBLOCK) && !errors.Is(err, unix.EINTR) {
			return nil, h.fault("locking", err)
		}
		if !time.Now().Before(deadline) {
			return nil, fmt.Errorf("locking %s: %w", h.name, ErrLocked)
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err() //nolint:wrapcheck // the caller's own
		case <-time.After(lockPoll):
		}
	}
}
