package supervisor

import (
	"context"
	"encoding/xml"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/wzshiming/jumpway/privileged"
)

// launchd runs the runtime as a job of the user, or of the system for root. The job is not of a directory launchd loads
// jobs from, so that it lasts until the user logs out.
type launchd struct{ label, dir string }

func systemKeeper(name, dir string) Keeper { return launchd{label: name, dir: dir} }

// domains are where the job may go: the graphical session of the user, or their processes without one.
func domains() []string {
	uid := os.Geteuid()
	if uid == 0 {
		return []string{"system"}
	}
	return []string{"gui/" + strconv.Itoa(uid), "user/" + strconv.Itoa(uid)}
}

// managerTimeout bounds each question to the service manager, and how long it takes for a job that ends to be gone.
const managerTimeout = 20 * time.Second

func launchctl(ctx context.Context, args ...string) error {
	ctx, cancel := context.WithTimeout(ctx, managerTimeout)
	defer cancel()
	if out, err := exec.CommandContext(ctx, "launchctl", args...).CombinedOutput(); err != nil {
		return fmt.Errorf("launchctl %s: %w: %s", strings.Join(args, " "), err, strings.TrimSpace(string(out)))
	}
	return nil
}

func (k launchd) Start(ctx context.Context, path string) error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	if err := k.Stop(ctx); err != nil {
		return err
	}
	plist := filepath.Join(filepath.Dir(path), k.label+".plist")
	logs := filepath.Join(k.dir, "logs")
	if err := os.MkdirAll(logs, 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(plist, []byte(k.plist(exe, path, filepath.Join(logs, "runtime.err.log"))), 0o644); err != nil {
		return err
	}
	for _, domain := range domains() {
		if err = launchctl(ctx, "bootstrap", domain, plist); err == nil {
			return nil
		}
	}
	return err
}

// Stop has launchd forget the job, and waits until it did.
func (k launchd) Stop(ctx context.Context) error {
	for _, domain := range domains() {
		target := domain + "/" + k.label
		for deadline := time.Now().Add(managerTimeout); launchctl(ctx, "print", target) == nil; {
			// It fails while the job ends.
			_ = launchctl(ctx, "bootout", target)
			if ctx.Err() != nil {
				return ctx.Err()
			}
			if time.Now().After(deadline) {
				return fmt.Errorf("launchd still has the job %s", target)
			}
			time.Sleep(50 * time.Millisecond)
		}
	}
	return nil
}

// plist is the job: it runs at once, and again after it failed.
func (k launchd) plist(exe, path, output string) string {
	text := func(s string) string {
		var b strings.Builder
		_ = xml.EscapeText(&b, []byte(s))
		return "<string>" + b.String() + "</string>\n"
	}
	return `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
	<key>Label</key>
	` + text(k.label) + `	<key>ProgramArguments</key>
	<array>
		` + text(exe) + `		` + text(privileged.RuntimeCommand) + `		` + text(path) + `	</array>
	<key>RunAtLoad</key>
	<true/>
	<key>KeepAlive</key>
	<dict>
		<key>SuccessfulExit</key>
		<false/>
	</dict>
	<key>ThrottleInterval</key>
	<integer>1</integer>
	<key>ProcessType</key>
	<string>Interactive</string>
	<key>StandardErrorPath</key>
	` + text(output) + `</dict>
</plist>
`
}
