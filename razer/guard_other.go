//go:build !windows

package razer

import (
	"context"
	"errors"
	"time"

	"github.com/ushineko/sanshoku/hidraw"
)

// nodeLocker is a node that can be locked: a *hidraw.Handle on Linux.
type nodeLocker interface {
	Lock(ctx context.Context, wait time.Duration) (func(), error)
}

// nodeGuard is the flock on the node itself.
type nodeGuard struct{ node nodeLocker }

// newGuard is the node's own lock, or none where the node has none.
func newGuard(node any) guard {
	if n, ok := node.(nodeLocker); ok {
		return nodeGuard{n}
	}
	return nil
}

/*
take locks the node. A node that will not take the lock is gone on without:
the reply check (spec 049 R5) is what is left. A context that ends is the
caller's.
*/
func (g nodeGuard) take(ctx context.Context, wait time.Duration) (func(), error) {
	release, err := g.node.Lock(ctx, wait)
	switch {
	case errors.Is(err, hidraw.ErrLocked):
		return nil, errLockBusy
	case err != nil && ctx.Err() != nil:
		return nil, err //nolint:wrapcheck // the caller's own
	case err != nil:
		return func() {}, nil //nolint:nilerr // no lock to be had: go on without it (spec 049 R4)
	}
	return release, nil
}
