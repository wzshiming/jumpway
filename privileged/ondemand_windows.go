package privileged

import (
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"time"

	"github.com/kardianos/service"
	"golang.org/x/sys/windows"

	"github.com/wzshiming/jumpway/keepalive"
	"github.com/wzshiming/jumpway/log"
)

// On Windows, which cannot start a service when a socket is connected to, the service starts on demand: JumpWay starts
// it, as the user it was installed for, whom it lets start it, and the service stops itself once it is done.

// serviceInstalled reports whether the service is installed.
func serviceInstalled() bool { return kardianosInstalled() }

// startWait bounds how long startOnDemand waits for the service it starts to answer.
const startWait = 10 * time.Second

// activatedListener returns nil: Windows hands the service no socket, it listens itself.
func activatedListener() (net.Listener, error) { return nil, nil }

// startedOnDemand tells whether the service stops once it is done: when it runs as a Windows service, which JumpWay starts.
func startedOnDemand(bool) bool { return !service.Interactive() }

// stopService asks the service control manager to stop the service, which then stops it as it stops it otherwise.
func stopService(*program) {
	s, done, err := openService(windows.SERVICE_STOP)
	if err != nil {
		log.Warn("Stop the privileged service", "err", err)
		return
	}
	defer done()
	var status windows.SERVICE_STATUS
	if err := windows.ControlService(s, windows.SERVICE_CONTROL_STOP, &status); err != nil {
		log.Warn("Stop the privileged service", "err", err)
	}
}

// startOnDemand starts the service unless it answers on socket already, and waits until it does, or until ctx is done
// or startWait passed.
func startOnDemand(ctx context.Context, socket string) error {
	if answers(socket) {
		return nil
	}
	s, done, err := openService(windows.SERVICE_START | windows.SERVICE_QUERY_STATUS)
	if err != nil {
		return err
	}
	defer done()
	deadline := time.Now().Add(startWait)
	for {
		// It may be stopping: it starts again once stopped.
		err := windows.StartService(s, 0, nil)
		if err != nil && !errors.Is(err, windows.ERROR_SERVICE_ALREADY_RUNNING) && !errors.Is(err, windows.ERROR_SERVICE_CANNOT_ACCEPT_CTRL) {
			return fmt.Errorf("start the privileged service: %w", err)
		}
		if answers(socket) {
			return nil
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("the privileged service does not answer %s after %s", socket, startWait)
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(100 * time.Millisecond):
		}
	}
}

// ready tells whether the service runs the runtime when asked: whether this user may start it, as the user it was
// installed for may, or administrators.
func ready(string) bool {
	_, done, err := openService(windows.SERVICE_START | windows.SERVICE_QUERY_STATUS)
	if err != nil {
		return false
	}
	done()
	return true
}

// installService installs the service of exe for user, started on demand, and lets user start it.
func installService(exe, user string) error {
	svc, err := service.New(nil, serviceConfig(exe, user))
	if err != nil {
		return err
	}
	if err := svc.Install(); err != nil {
		return fmt.Errorf("install the service: %w", err)
	}
	// Windows starts it again after it fails.
	if _, err := keepalive.Apply(serviceName, false); err != nil {
		return fmt.Errorf("have the service started again after a failure: %w", err)
	}
	if err := grantStart(user); err != nil {
		return fmt.Errorf("let user %s start the service: %w", user, err)
	}
	return nil
}

// uninstallService stops and removes the service, as this build or an earlier one installed it.
func uninstallService(exe string) { uninstallKardianos(exe) }

// grantStart lets the account of SID user start the service and query its state, in addition to whom its access list
// lets already.
func grantStart(user string) error {
	sid, err := windows.StringToSid(user)
	if err != nil {
		return err
	}
	s, done, err := openService(windows.READ_CONTROL | windows.WRITE_DAC)
	if err != nil {
		return err
	}
	defer done()
	sd, err := windows.GetSecurityInfo(s, windows.SE_SERVICE, windows.DACL_SECURITY_INFORMATION)
	if err != nil {
		return err
	}
	dacl, _, err := sd.DACL()
	if err != nil {
		return err
	}
	acl, err := windows.ACLFromEntries([]windows.EXPLICIT_ACCESS{{
		AccessPermissions: windows.SERVICE_START | windows.SERVICE_QUERY_STATUS,
		AccessMode:        windows.GRANT_ACCESS,
		Inheritance:       windows.NO_INHERITANCE,
		Trustee: windows.TRUSTEE{
			TrusteeForm:  windows.TRUSTEE_IS_SID,
			TrusteeType:  windows.TRUSTEE_IS_USER,
			TrusteeValue: windows.TrusteeValueFromSID(sid),
		},
	}}, dacl)
	if err != nil {
		return err
	}
	return windows.SetSecurityInfo(s, windows.SE_SERVICE, windows.DACL_SECURITY_INFORMATION, nil, nil, acl, nil)
}

// openService opens the service with access, and returns the function that closes it. The service control manager is
// opened with the least access, which every user has.
func openService(access uint32) (windows.Handle, func(), error) {
	scm, err := windows.OpenSCManager(nil, nil, windows.SC_MANAGER_CONNECT)
	if err != nil {
		return 0, nil, err
	}
	name, err := windows.UTF16PtrFromString(serviceName)
	if err != nil {
		_ = windows.CloseServiceHandle(scm)
		return 0, nil, err
	}
	s, err := windows.OpenService(scm, name, access)
	if err != nil {
		_ = windows.CloseServiceHandle(scm)
		return 0, nil, err
	}
	return s, func() {
		_ = windows.CloseServiceHandle(s)
		_ = windows.CloseServiceHandle(scm)
	}, nil
}

// listen opens the socket at path, replacing what is left there. It replaces the access list of its directory with one
// that gives SYSTEM and the Administrators group full control and user only what it needs to connect.
func listen(path, user string) (net.Listener, error) {
	if err := makeSocketDir(filepath.Dir(path), user); err != nil {
		return nil, err
	}
	if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	return net.Listen("unix", path)
}

// makeSocketDir makes dir for administrators, and gives user only what it needs to connect to the sockets in it.
func makeSocketDir(dir, user string) error {
	if _, err := windows.StringToSid(user); err != nil {
		return fmt.Errorf("the user %q is not a SID: %w", user, err)
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	// Enough to go through the directory, and to read and write the sockets.
	if err := restrict(dir, administratorsAlone+"(A;;FX;;;"+user+")(A;OIIO;FRFW;;;"+user+")"); err != nil {
		return fmt.Errorf("restrict %s: %w", dir, err)
	}
	return nil
}

// makeStateDir makes dir for administrators alone.
func makeStateDir(dir string) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	return restrict(dir, administratorsAlone)
}

// makePrivateDir makes dir for administrators alone.
func makePrivateDir(dir string) error { return makeStateDir(dir) }

// administratorsAlone gives SYSTEM and the Administrators group full control, and nobody else anything, in the Security
// Descriptor Definition Language.
const administratorsAlone = "D:P(A;OICI;FA;;;SY)(A;OICI;FA;;;BA)"

// restrict replaces the access list of the directory at path with the one of sddl, protected from what path would
// inherit.
func restrict(path, sddl string) error {
	sd, err := windows.SecurityDescriptorFromString(sddl)
	if err != nil {
		return err
	}
	dacl, _, err := sd.DACL()
	if err != nil {
		return err
	}
	return windows.SetNamedSecurityInfo(path, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION|windows.PROTECTED_DACL_SECURITY_INFORMATION, nil, nil, dacl, nil)
}

// pending tells whether the service runs, as it does while it waits after a failure. Its state is for administrators
// alone.
func pending() bool {
	s, done, err := openService(windows.SERVICE_QUERY_STATUS)
	if err != nil {
		return false
	}
	defer done()
	var status windows.SERVICE_STATUS
	return windows.QueryServiceStatus(s, &status) == nil && status.CurrentState != windows.SERVICE_STOPPED
}

// beginAnew ends the process as a failure, for Windows to start it again; the service is always started on demand here.
func beginAnew(string, []string) { os.Exit(1) }
