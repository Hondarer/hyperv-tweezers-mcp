// Package vmlock lets the tweezers processes of a user take turns with a VM.
package vmlock

import (
	"context"
	"fmt"
	"runtime"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Uses of a VM that do not wait for each other.
const (
	Exec  = "exec"
	Input = "input"
)

// Lock waits until nobody else of this user holds the VM for the same use, in this process or in another one, such
// as a session that runs elevated.
func Lock(ctx context.Context, use, vmID string) (unlock func(), err error) {
	user, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		return nil, err
	}
	sid := user.User.Sid.String()
	// Without this, only elevated processes could open what an elevated process created.
	sd, err := windows.SecurityDescriptorFromString("D:P(A;;GA;;;" + sid + ")S:(ML;;NW;;;ME)")
	if err != nil {
		return nil, err
	}
	name, err := windows.UTF16PtrFromString(`Global\tweezers-` + use + "-" + sid + "-" + strings.ToLower(vmID))
	if err != nil {
		return nil, err
	}
	sa := &windows.SecurityAttributes{SecurityDescriptor: sd}
	sa.Length = uint32(unsafe.Sizeof(*sa))
	mutex, err := windows.CreateMutex(sa, false, name)
	if mutex == 0 {
		return nil, fmt.Errorf("wait for other calls: %w", err)
	}
	acquired, release, released := make(chan error), make(chan struct{}), make(chan struct{})
	go func() {
		defer close(released)
		// A mutex belongs to the thread that waited for it. Windows releases it when the process ends.
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		defer windows.CloseHandle(mutex)
		for {
			if ctx.Err() != nil {
				acquired <- ctx.Err()
				return
			}
			event, err := windows.WaitForSingleObject(mutex, 100) // milliseconds
			if err != nil {
				acquired <- fmt.Errorf("wait for other calls: %w", err)
				return
			}
			// It is abandoned when the process that held it was killed.
			if event == windows.WAIT_OBJECT_0 || event == windows.WAIT_ABANDONED {
				break
			}
		}
		acquired <- nil
		<-release
		windows.ReleaseMutex(mutex)
	}()
	if err := <-acquired; err != nil {
		return nil, err
	}
	return func() { close(release); <-released }, nil
}
