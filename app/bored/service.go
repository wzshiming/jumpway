package bored

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"time"

	"github.com/kardianos/service"

	"github.com/wzshiming/jumpway"
	"github.com/wzshiming/jumpway/keepalive"
)

// serviceName names the service, apart from that of JumpWay itself.
const serviceName = jumpway.AppName + "Bored"

// serviceCommand is what the service manager runs, rather than run.
const serviceCommand = "service"

// ofUser tells whether the service is of the user, rather than of the system.
func ofUser() bool { return runtime.GOOS != "windows" && !isElevated() }

// serviceConfig is the service that runs t.
func serviceConfig(t target, user bool) *service.Config {
	wantedBy := "multi-user.target"
	if user {
		wantedBy = "default.target"
	}
	return &service.Config{
		Name:        serviceName,
		DisplayName: jumpway.AppName + " bored",
		Description: "The headless runtime of " + jumpway.AppName,
		Arguments:   []string{Command, "-d", t.dir, "-f", t.file, serviceCommand},
		Option: service.KeyValue{
			"UserService": user,
			"RunAtLoad":   true,
			// keepalive replaces it after the install.
			"KeepAlive":     false,
			"LogDirectory":  filepath.Join(t.dir, "logs"),
			"SystemdScript": systemdUnit(wantedBy),
		},
	}
}

// systemdUnit is the template of the unit: it is started again a second after a failure, however often, reads its
// configuration again on `systemctl reload`, and logs to the journal.
func systemdUnit(wantedBy string) string {
	return `[Unit]
Description={{Description}}
StartLimitIntervalSec=0

[Service]
ExecStart={{Path | cmdEscape}}{{range Arguments}} {{. | cmd}}{{end}}
ExecReload=/bin/kill -HUP $MAINPID
Restart=on-failure
RestartSec=1

[Install]
WantedBy=` + wantedBy + `
`
}

// manage runs the command that manages the service.
func manage(command string, t target) error {
	svc, err := service.New(nil, serviceConfig(t, ofUser()))
	if err != nil {
		return err
	}
	switch command {
	case "install":
		return install(svc, t)
	case "start":
		return svc.Start()
	case "stop":
		return svc.Stop()
	case "remove":
		if status, err := svc.Status(); errors.Is(err, service.ErrNotInstalled) {
			return nil
		} else if status == service.StatusRunning {
			if err := svc.Stop(); err != nil {
				return err
			}
		}
		return svc.Uninstall()
	case "status":
		status, err := svc.Status()
		text := map[service.Status]string{service.StatusRunning: "running", service.StatusStopped: "stopped"}[status]
		if errors.Is(err, service.ErrNotInstalled) {
			text, err = "not installed", nil
		}
		if err != nil {
			return err
		}
		fmt.Println(text)
		return nil
	default:
		return fmt.Errorf("no such command: %q, which are run, install, start, stop, remove, status", command)
	}
}

// install installs svc, in place of the one that is there, for another file, and starts it.
func install(svc service.Service, t target) error {
	if err := t.check(); err != nil {
		return err
	}
	if _, err := os.Stat(t.file); err != nil {
		return err
	}
	if isElevated() {
		// The service runs it with the privileges at each start, whatever it is by then.
		exe, err := os.Executable()
		if err != nil {
			return err
		}
		if err := Guard(exe); err != nil {
			return fmt.Errorf("the service would run with administrator privileges a jumpway that others can change: %w", err)
		}
	}
	if err := manage("remove", t); err != nil {
		return fmt.Errorf("remove the service before: %w", err)
	}
	if runtime.GOOS == "darwin" {
		if err := os.MkdirAll(filepath.Join(t.dir, "logs"), 0o755); err != nil {
			return err
		}
	}
	if err := svc.Install(); err != nil {
		return err
	}
	if runtime.GOOS != "linux" {
		// The unit of systemd has it already.
		if _, err := keepalive.Apply(serviceName, ofUser()); err != nil {
			return fmt.Errorf("have the service started again after a failure: %w", err)
		}
	}
	return svc.Start()
}

// runAsService is run for the service manager, which starts it again at once when it fails: it waits first after failures in
// a row.
func runAsService(ctx context.Context, t target, reloads <-chan struct{}, output io.Writer) error {
	if err := t.check(); err != nil {
		return err
	}
	return underManager(ctx, t, output, func(ctx context.Context, output io.Writer) error {
		wait, err := keepalive.Begin(t.dir)
		if err != nil {
			_, _ = fmt.Fprintln(output, "record the run, to wait after failures in a row:", err)
		}
		select {
		case <-ctx.Done():
		case <-time.After(wait):
			if err := run(ctx, t, reloads, output); err != nil {
				return err
			}
		}
		return keepalive.End(t.dir)
	})
}
