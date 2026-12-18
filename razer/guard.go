package razer

import (
	"context"
	"errors"
	"time"
)

/*
The lock Razer programs take turns by (spec 049).

A Razer device keeps one reply. A program that writes between another's
request and its read leaves its own reply there, so every exchange -- a
battery getter, a lighting report -- holds a lock from its request to its
final read, and lets go before the next.

On Windows the lock is the named mutex OpenRGB holds around every Razer
report (Controllers/RazerController/RazerDeviceGuard.cpp), which uncoil and
PadForge take too. Razer's own software is not known to take it. Linux has no
convention, so the lock is an flock on the node (hidraw.Handle.Lock), which
every program built on this module takes.
*/

const (
	// frameWait is how long a lighting report waits for the lock before the
	// frame is skipped: uncoil's wait. The next frame carries the newest
	// colours, so a skipped one is not missed.
	frameWait = 25 * time.Millisecond
	// commandWait is how long a getter waits: LibreHardwareMonitor's wait
	// for its own Razer lock (RazerFanController.cs).
	commandWait = 250 * time.Millisecond
)

// errLockBusy is the lock held by another program for the whole wait.
var errLockBusy = errors.New("another program holds the Razer lock")

// guard takes the lock for one exchange and returns what releases it.
type guard interface {
	take(ctx context.Context, wait time.Duration) (func(), error)
}

/*
hold takes g for one exchange. A nil guard is no lock, as a test's device
has. A wait that runs out is errLockBusy; a lock that cannot be had at all is
gone on without (spec 049 R4), which the platform's guard decides.
*/
func hold(ctx context.Context, g guard, wait time.Duration) (func(), error) {
	if g == nil {
		return func() {}, nil
	}
	return g.take(ctx, wait)
}
