//go:build windows

package namedmutex

import (
	"errors"
	"fmt"
	"runtime"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// ErrTimeout is a mutex another program held for the whole wait.
var ErrTimeout = errors.New("another program holds the mutex")

/*
sharedDACL lets every account wait on the mutex and release it, and nothing
else: SYNCHRONIZE (0x00100000) and MUTEX_MODIFY_STATE (0x0001) for Everyone.
A mutex created with its default security can be opened only by the account
that made it, SYSTEM and administrators, so a service and a signed-in user
sharing it would lock out whichever came second. LibreHardwareMonitor, Aurora
and PadForge give Everyone full control; no program needs to change the
mutex's security, so this gives less (spec 049 R1).
*/
const sharedDACL = "D:(A;;0x00100001;;;WD)"

/*
Lock takes the named mutex, waiting at most wait, and returns the function
that releases it. That function must be called from the goroutine that took
the mutex, which is held to its OS thread until then: a mutex is owned by the
thread that waited on it, and only that thread can release it (sanshoku #120).

The mutex is opened, asking only to wait on it, before it is created: it
usually exists already, made by another program, and its security may refuse
the full access CreateMutex asks for, even to an administrator (spec 044's
bench run). Where it does not exist it is created with default security, or,
with shared, with a DACL every account may wait on.

A mutex whose owner ended without releasing it is taken and used: the
abandoned case belongs to the next waiter, as OpenRGB and uncoil treat it. A
wait that runs out is ErrTimeout.
*/
func Lock(name string, wait time.Duration, shared bool) (func(), error) {
	h, err := open(name, shared)
	if err != nil {
		return nil, err
	}
	runtime.LockOSThread()
	ev, err := windows.WaitForSingleObject(h, milliseconds(wait))
	fail := func(e error) (func(), error) {
		runtime.UnlockOSThread()
		_ = windows.CloseHandle(h)
		return nil, e
	}
	if err == nil && ev == uint32(windows.WAIT_TIMEOUT) {
		return fail(fmt.Errorf("the %s mutex: %w", name, ErrTimeout))
	}
	if err != nil {
		return fail(fmt.Errorf("waiting for the %s mutex: %w", name, err))
	}
	if ev != windows.WAIT_OBJECT_0 && ev != windows.WAIT_ABANDONED {
		return fail(fmt.Errorf("waiting for the %s mutex: wait result %#x", name, ev))
	}
	return func() {
		_ = windows.ReleaseMutex(h)
		runtime.UnlockOSThread()
		_ = windows.CloseHandle(h)
	}, nil
}

// open opens the mutex to wait on, or creates it.
func open(name string, shared bool) (windows.Handle, error) {
	n, err := windows.UTF16PtrFromString(name)
	if err != nil {
		return 0, fmt.Errorf("the %s mutex: %w", name, err)
	}
	if h, err := windows.OpenMutex(windows.SYNCHRONIZE, false, n); err == nil {
		return h, nil
	}
	var sa *windows.SecurityAttributes
	if shared {
		sd, err := windows.SecurityDescriptorFromString(sharedDACL)
		if err != nil {
			return 0, fmt.Errorf("the %s mutex's security: %w", name, err)
		}
		sa = &windows.SecurityAttributes{SecurityDescriptor: sd}
		sa.Length = uint32(unsafe.Sizeof(*sa))
	}
	h, err := windows.CreateMutex(sa, false, n)
	if err != nil && h == 0 {
		return 0, fmt.Errorf("the %s mutex: %w", name, err)
	}
	return h, nil
}

// milliseconds is a wait as WaitForSingleObject takes it, never negative.
func milliseconds(d time.Duration) uint32 {
	if d <= 0 {
		return 0
	}
	return uint32(d.Milliseconds()) //nolint:gosec // waits are seconds at most
}
