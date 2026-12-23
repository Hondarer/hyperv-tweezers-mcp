package guest

import (
	"context"
	"fmt"
	"runtime"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
)

// lock waits until no other call of this user runs in the VM, in this process or in another one, such as a
// session that runs elevated. PowerShell Direct mixes up sessions that are opened at the same time: they fail
// with errors about the credential, and so may the ones that follow.
func lock(ctx context.Context, vmID string) (unlock func(), err error) {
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
	name, err := windows.UTF16PtrFromString(`Global\tweezers-exec-` + sid + "-" + strings.ToLower(vmID))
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
