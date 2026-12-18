//go:build linux

package hidraw

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

/*
Two handles on one node take turns (spec 049 R2): while one holds the lock the
other's wait runs out with ErrLocked, and once it is released the other takes
it. A file stands in for the node; flock is the same call on either.
*/
func TestTwoHandlesOnANodeTakeTurns(t *testing.T) {
	path := filepath.Join(t.TempDir(), "hidraw0")
	require.NoError(t, os.WriteFile(path, nil, 0o600))
	a, err := Open(path)
	require.NoError(t, err)
	defer func() { _ = a.Close() }()
	b, err := Open(path)
	require.NoError(t, err)
	defer func() { _ = b.Close() }()

	ctx := context.Background()
	release, err := a.Lock(ctx, 10*time.Millisecond)
	require.NoError(t, err)

	start := time.Now()
	_, err = b.Lock(ctx, 30*time.Millisecond)
	require.ErrorIs(t, err, ErrLocked, "a second handle took a node the first held")
	assert.GreaterOrEqual(t, time.Since(start), 30*time.Millisecond, "the wait gave up before its time")

	release()
	releaseB, err := b.Lock(ctx, 10*time.Millisecond)
	require.NoError(t, err, "the lock was not given up")
	releaseB()
}

// A context that ends stops the wait with the context's error, not ErrLocked.
func TestALockWaitEndsWithItsContext(t *testing.T) {
	path := filepath.Join(t.TempDir(), "hidraw0")
	require.NoError(t, os.WriteFile(path, nil, 0o600))
	a, err := Open(path)
	require.NoError(t, err)
	defer func() { _ = a.Close() }()
	b, err := Open(path)
	require.NoError(t, err)
	defer func() { _ = b.Close() }()

	release, err := a.Lock(context.Background(), 0)
	require.NoError(t, err)
	defer release()

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err = b.Lock(ctx, time.Second)
	require.ErrorIs(t, err, context.Canceled)
}
