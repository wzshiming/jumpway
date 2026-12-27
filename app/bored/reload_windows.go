package bored

import (
	"fmt"
	"sync"

	"golang.org/x/sys/windows"
)

// eventName is the event of the process pid; Global, as the runtime may run in another session than who signals it.
func eventName(pid uint32) (*uint16, error) {
	return windows.UTF16PtrFromString(fmt.Sprintf(`Global\jumpway-bored-reload-%d`, pid))
}

// NotifyReloads returns a channel that receives when a reload of this process is asked for, until stop is called.
func NotifyReloads() (signals <-chan struct{}, stop func(), err error) {
	name, err := eventName(windows.GetCurrentProcessId())
	if err != nil {
		return nil, nil, err
	}
	// Both reset themselves as a wait takes them.
	event, err := windows.CreateEvent(nil, 0, 0, name)
	if err != nil && (event == 0 || err != windows.ERROR_ALREADY_EXISTS) {
		return nil, nil, fmt.Errorf("create the reload event: %w", err)
	}
	quit, err := windows.CreateEvent(nil, 0, 0, nil)
	if err != nil {
		windows.CloseHandle(event)
		return nil, nil, fmt.Errorf("create an event: %w", err)
	}
	reloads, done := make(chan struct{}, 1), make(chan struct{})
	go func() {
		defer close(done)
		for {
			index, err := windows.WaitForMultipleObjects([]windows.Handle{quit, event}, false, windows.INFINITE)
			if err != nil || index != windows.WAIT_OBJECT_0+1 {
				return
			}
			askReload(reloads)
		}
	}()
	return reloads, sync.OnceFunc(func() {
		windows.SetEvent(quit)
		<-done
		windows.CloseHandle(quit)
		windows.CloseHandle(event)
	}), nil
}

// SendReload asks the process pid, a runtime, for a reload.
func SendReload(pid int) error {
	name, err := eventName(uint32(pid))
	if err != nil {
		return err
	}
	event, err := windows.OpenEvent(windows.EVENT_MODIFY_STATE, false, name)
	if err != nil {
		return fmt.Errorf("process %d takes no reload: %w", pid, err)
	}
	defer windows.CloseHandle(event)
	return windows.SetEvent(event)
}
