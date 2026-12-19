//go:build windows

package namedmutex

import (
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/sys/windows"
)

// testName is a mutex nothing else knows. Never a name another program uses:
// a test that held one would hold up every program waiting for it.
func testName(t *testing.T) string {
	t.Helper()
	return fmt.Sprintf(`Local\sanshoku-test-%d-%d`, os.Getpid(), time.Now().UnixNano())
}

/*
A shared mutex is created so that every account may wait on it and release
it, and nothing more (spec 049 R1): its DACL is one rule, Everyone, with
SYNCHRONIZE and MUTEX_MODIFY_STATE.
*/
func TestASharedMutexIsOneEveryAccountMayWaitOn(t *testing.T) {
	name := testName(t)
	release, err := Lock(name, time.Second, true)
	require.NoError(t, err)
	defer release()

	n, err := windows.UTF16PtrFromString(name)
	require.NoError(t, err)
	h, err := windows.OpenMutex(windows.READ_CONTROL, false, n)
	require.NoError(t, err)
	defer func() { _ = windows.CloseHandle(h) }()
	sd, err := windows.GetSecurityInfo(h, windows.SE_KERNEL_OBJECT, windows.DACL_SECURITY_INFORMATION)
	require.NoError(t, err)
	sddl := strings.ToUpper(sd.String())
	at := strings.Index(sddl, "D:")
	require.GreaterOrEqual(t, at, 0, "no DACL in %s", sddl)
	assert.Equal(t, "D:(A;;0X100001;;;WD)", sddl[at:])
}

/*
A mutex held elsewhere is waited for, then given up with ErrTimeout. The
holder is another goroutine on another thread, as another program would be.
*/
func TestAHeldMutexTimesOut(t *testing.T) {
	name := testName(t)
	held := make(chan func())
	go func() {
		release, err := Lock(name, time.Second, true)
		if err != nil {
			held <- nil
			return
		}
		held <- release
		<-held
		release()
	}()
	release := <-held
	require.NotNil(t, release)

	start := time.Now()
	_, err := Lock(name, 50*time.Millisecond, true)
	require.ErrorIs(t, err, ErrTimeout)
	assert.GreaterOrEqual(t, time.Since(start), 40*time.Millisecond)
	held <- nil

	again, err := Lock(name, time.Second, true)
	require.NoError(t, err, "the mutex was not let go")
	again()
}
