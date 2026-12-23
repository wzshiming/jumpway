package tray

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"

	"github.com/wzshiming/jumpway/app/api"
	"github.com/wzshiming/jumpway/app/control"
	"github.com/wzshiming/jumpway/settings"
)

func captureClipboard(test *testing.T) *[]string {
	test.Helper()
	var written []string
	swap(test, &writeClipboard, func(text string) error {
		written = append(written, text)
		return nil
	})
	return &written
}

// exportKind is the default command of Copy Proxy Command named label, with command expanding it for an address.
type exportKind struct {
	settings.CopyCommand
	command func(address string) string
}

func exportKindByLabel(test *testing.T, label string) exportKind {
	test.Helper()
	for _, kind := range settings.DefaultCopyCommands {
		if kind.Name == label {
			return exportKind{kind, func(address string) string { return kind.Expand(settings.CopyValues{Address: address}) }}
		}
	}
	test.Fatalf("export kind %q missing from %+v", label, settings.DefaultCopyCommands)
	return exportKind{}
}

func stubCommands(test *testing.T, script string, names ...string) string {
	test.Helper()
	dir := test.TempDir()
	for _, name := range names {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("#!/bin/sh\n"+script), 0o755); err != nil {
			test.Fatal(err)
		}
	}
	test.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	return dir
}

func TestExportCommandUsesLiveLocalRule(test *testing.T) {
	// log.Error raises a desktop alert through these.
	stubCommands(test, "", "osascript", "notify-send")
	written := captureClipboard(test)
	state := &ttState{Snapshot: control.Snapshot{Rules: []api.Rule{
		{Name: "alpha", Address: "127.0.0.1:1097", HTTP: true},
		{Name: "remote", Address: "127.0.0.1:2097", Remote: true, HTTP: true},
		{Name: "database", Address: "127.0.0.1:15432", Target: "10.0.0.5:5432"},
		{Name: "wildcard", ListenAddress: "0.0.0.0:1197", HTTP: true},
		{Name: "socks", Address: "127.0.0.1:1081"},
	}}}
	app := ttMenuApp(state)
	shell := exportKindByLabel(test, "Shell")
	for _, name := range []string{"remote", "database", "socks", "missing"} {
		app.exportCommand(shell.CopyCommand, name)
	}
	if len(*written) != 0 {
		test.Fatalf("non-local or non-HTTP rule exported: %q", *written)
	}
	app.exportCommand(shell.CopyCommand, "wildcard")
	app.exportCommand(shell.CopyCommand, "alpha")
	state.set(func(s *control.Snapshot) { s.Rules[0].Address = "127.0.0.1:1199" })
	app.exportCommand(shell.CopyCommand, "alpha")
	want := []string{
		"export http_proxy=http://127.0.0.1:1197\nexport https_proxy=http://127.0.0.1:1197\nexport no_proxy=''\nexport HTTP_PROXY=http://127.0.0.1:1197\nexport HTTPS_PROXY=http://127.0.0.1:1197\nexport NO_PROXY=''",
		"export http_proxy=http://127.0.0.1:1097\nexport https_proxy=http://127.0.0.1:1097\nexport no_proxy=''\nexport HTTP_PROXY=http://127.0.0.1:1097\nexport HTTPS_PROXY=http://127.0.0.1:1097\nexport NO_PROXY=''",
		"export http_proxy=http://127.0.0.1:1199\nexport https_proxy=http://127.0.0.1:1199\nexport no_proxy=''\nexport HTTP_PROXY=http://127.0.0.1:1199\nexport HTTPS_PROXY=http://127.0.0.1:1199\nexport NO_PROXY=''",
	}
	if !reflect.DeepEqual(*written, want) {
		test.Fatalf("clipboard = %q, want %q", *written, want)
	}
	writeClipboard = func(string) error { return errors.New("clipboard unavailable") }
	app.exportCommand(shell.CopyCommand, "alpha")
}

func TestExportCommandKinds(test *testing.T) {
	want := []struct{ label, command string }{
		{"Shell", "export http_proxy=http://127.0.0.1:1097\nexport https_proxy=http://127.0.0.1:1097\nexport no_proxy='localhost,*.local'\nexport HTTP_PROXY=http://127.0.0.1:1097\nexport HTTPS_PROXY=http://127.0.0.1:1097\nexport NO_PROXY='localhost,*.local'"},
		{"Shell git", "export GIT_SSH_COMMAND='ssh -o ProxyCommand=\"nc -x 127.0.0.1:1097 %h %p\"'\nexport http_proxy=http://127.0.0.1:1097\nexport https_proxy=http://127.0.0.1:1097\nexport no_proxy='localhost,*.local'\nexport HTTP_PROXY=http://127.0.0.1:1097\nexport HTTPS_PROXY=http://127.0.0.1:1097\nexport NO_PROXY='localhost,*.local'"},
		{"Cmd", "set \"http_proxy=http://127.0.0.1:1097\"\nset \"https_proxy=http://127.0.0.1:1097\"\nset \"no_proxy=localhost,*.local\""},
		{"Cmd git", "set \"GIT_SSH_COMMAND=ssh -o ProxyCommand='connect -S 127.0.0.1:1097 %h %p'\"\nset \"http_proxy=http://127.0.0.1:1097\"\nset \"https_proxy=http://127.0.0.1:1097\"\nset \"no_proxy=localhost,*.local\""},
		{"PowerShell", "$env:http_proxy='http://127.0.0.1:1097'\n$env:https_proxy='http://127.0.0.1:1097'\n$env:no_proxy='localhost,*.local'"},
		{"PowerShell git", "$env:GIT_SSH_COMMAND='ssh -o ProxyCommand=\"connect -S 127.0.0.1:1097 %h %p\"'\n$env:http_proxy='http://127.0.0.1:1097'\n$env:https_proxy='http://127.0.0.1:1097'\n$env:no_proxy='localhost,*.local'"},
	}
	if len(settings.DefaultCopyCommands) != len(want) {
		test.Fatalf("%d export kinds, want %d", len(settings.DefaultCopyCommands), len(want))
	}
	for index, kind := range settings.DefaultCopyCommands {
		if kind.Name != want[index].label {
			test.Errorf("export kind %d = %q, want %q", index, kind.Name, want[index].label)
		}
		if got := kind.Expand(settings.CopyValues{Address: "127.0.0.1:1097", NoProxy: []string{"localhost", "*.local"}}); got != want[index].command {
			test.Errorf("%s:\n got %q\nwant %q", kind.Name, got, want[index].command)
		}
	}
}

// runGitSSH launches ssh the way git runs GIT_SSH_COMMAND and returns the argv the ProxyCommand received.
func runGitSSH(test *testing.T, gitSSHCommand, record string) []string {
	test.Helper()
	ssh := exec.Command("sh", "-c", gitSSHCommand+` "$@"`, "sh",
		"-F", "/dev/null", "-o", "BatchMode=yes", "-o", "StrictHostKeyChecking=no", "-o", "UserKnownHostsFile=/dev/null",
		"-o", "ConnectTimeout=5", "-p", "2222", "example.invalid")
	out, err := ssh.CombinedOutput()
	if err == nil {
		test.Fatalf("ssh succeeded without a proxy: %s", out)
	}
	data, err := os.ReadFile(record)
	if err != nil {
		test.Fatalf("ssh never ran the ProxyCommand: %v: %s", err, out)
	}
	os.Remove(record)
	return strings.Split(strings.TrimSuffix(string(data), "\x00"), "\x00")
}

func TestExportCommandGitProxyCommands(test *testing.T) {
	if _, err := exec.LookPath("ssh"); err != nil || runtime.GOOS == "windows" {
		test.Skip("needs sh and ssh")
	}
	const address = "127.0.0.1:1097"
	dir := stubCommands(test, "printf '%s\\0' \"$@\" > \"$(dirname \"$0\")/argv\"\nexit 1\n", "nc", "connect")
	record := filepath.Join(dir, "argv")
	shellGit := exportKindByLabel(test, "Shell git").command(address)
	shellGitSSH, err := exec.Command("sh", "-c", shellGit+"\n"+`printf '%s' "$GIT_SSH_COMMAND"`).Output()
	if err != nil {
		test.Fatalf("sh: %v", err)
	}
	if got, want := runGitSSH(test, string(shellGitSSH), record), []string{"-x", address, "example.invalid", "2222"}; !reflect.DeepEqual(got, want) {
		test.Fatalf("nc argv = %q, want %q", got, want)
	}
	// Git for Windows hands GIT_SSH_COMMAND to its bundled sh.
	for label, gitSSHCommand := range map[string]string{
		"Cmd git":        `ssh -o ProxyCommand='connect -S 127.0.0.1:1097 %h %p'`,
		"PowerShell git": `ssh -o ProxyCommand="connect -S 127.0.0.1:1097 %h %p"`,
	} {
		if command := exportKindByLabel(test, label).command(address); !strings.Contains(command, gitSSHCommand) {
			test.Fatalf("%s = %q, want it to set GIT_SSH_COMMAND %q", label, command, gitSSHCommand)
		}
		if got, want := runGitSSH(test, gitSSHCommand, record), []string{"-S", address, "example.invalid", "2222"}; !reflect.DeepEqual(got, want) {
			test.Fatalf("%s connect argv = %q, want %q", label, got, want)
		}
	}
}

func TestExportCommandsFromConfig(test *testing.T) {
	commands := []settings.CopyCommand{{Name: "curl", Command: "curl -x http://{address} --noproxy {no_proxy} # {host}:{port} {pac}"}}
	state := &ttState{Snapshot: control.Snapshot{SystemProxy: settings.SystemProxy{CopyCommands: commands, PAC: "http://{address}/p.pac"},
		NoProxy: []string{"localhost", "10.0.0.0/8"}, Rules: []api.Rule{
			{Name: "alpha", Address: "127.0.0.1:1097", HTTP: true},
		}}}
	app := ttMenuApp(state)
	app.buildMenu()
	written := captureClipboard(test)
	app.exportCommand(commands[0], "alpha")
	if want := []string{"curl -x http://127.0.0.1:1097 --noproxy localhost,10.0.0.0/8 # 127.0.0.1:1097 http://127.0.0.1:1097/p.pac"}; !reflect.DeepEqual(*written, want) {
		test.Fatalf("clipboard = %q, want %q", *written, want)
	}
}

func TestExportShellSetsVariables(test *testing.T) {
	if runtime.GOOS == "windows" {
		test.Skip("needs sh")
	}
	shell := exportKindByLabel(test, "Shell").CopyCommand.Expand(settings.CopyValues{
		Address: "127.0.0.1:1097", NoProxy: []string{"localhost", "*.local", "10.0.0.0/8"},
	})
	dir := test.TempDir()
	// A file the pattern *.local would match, were the list not quoted.
	if err := os.WriteFile(filepath.Join(dir, "x.local"), nil, 0o600); err != nil {
		test.Fatal(err)
	}
	script := shell + "\n" + `printf '%s\n' "$http_proxy" "$HTTPS_PROXY" "$no_proxy" "$NO_PROXY"`
	command := exec.Command("sh", "-c", script)
	command.Dir = dir
	out, err := command.Output()
	if err != nil {
		test.Fatalf("sh: %v", err)
	}
	want := "http://127.0.0.1:1097\nhttp://127.0.0.1:1097\nlocalhost,*.local,10.0.0.0/8\nlocalhost,*.local,10.0.0.0/8\n"
	if string(out) != want {
		test.Fatalf("sh printed %q, want %q", out, want)
	}
}
