// Package bored runs the headless runtime of github.com/wzshiming/bored as the subcommand Command of jumpway, alone,
// without the app, and has the service manager of the system start it.
//
//	jumpway bored [-d DIR] [-f FILE] [run]     runs FILE until a signal, and reads it again on SIGHUP
//	jumpway bored [-d DIR] [-f FILE] install   has the service manager run that from now on, and at each start
//	jumpway bored start|stop|remove|status     manages the service
//	jumpway bored -reload PID                  has the one that runs as PID read its file again, on every system
//
// The service is of the user who installs it, and of the system when an administrator does, as the captures need; on
// Windows, which has no other, always of the system.
//
// With administrator privileges it takes a file only administrators can change: what the file names, such as the
// commands of cmd: hops, it runs with the privileges it has, see guard.
package bored

import (
	"context"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/signal"
	"path/filepath"
	"runtime/debug"
	"syscall"

	"github.com/wzshiming/bored"
	"github.com/wzshiming/bored/reload"
	"github.com/wzshiming/elevate"

	"github.com/wzshiming/jumpway/settings"
)

// Command is the subcommand of jumpway that Main is.
const Command = "bored"

// Main runs the subcommand with args, those past it, and returns its exit code.
func Main(args []string) int {
	err := execute(args, os.Stderr)
	if err == nil {
		return 0
	}
	_, _ = fmt.Fprintln(os.Stderr, Command+":", err)
	return 1
}

// target is what is run: the directory of the runtime and the configuration file, both absolute.
type target struct{ dir, file string }

func execute(args []string, stderr io.Writer) error {
	flags := flag.NewFlagSet(Command, flag.ContinueOnError)
	flags.SetOutput(stderr)
	dir := flags.String("d", "", "`directory` of the files of the runtime; bored in the config directory of JumpWay unless given")
	file := flags.String("f", "", "configuration `file`; config.yaml of the directory unless given")
	pid := flags.Int("reload", 0, "have the runtime that runs as process `PID` read its configuration again, and exit")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if flags.NArg() > 1 {
		return fmt.Errorf("unexpected arguments %q: flags go before the command", flags.Args()[1:])
	}
	if *pid != 0 {
		return reload.Send(*pid)
	}
	t, err := targetOf(*dir, *file)
	if err != nil {
		return err
	}
	switch command := flags.Arg(0); command {
	case "", "run":
		return serve(t, run)
	case serviceCommand:
		return serve(t, runAsService)
	default:
		return manage(command, t)
	}
}

func targetOf(dir, file string) (target, error) {
	if dir == "" {
		base, err := settings.DefaultDir()
		if err != nil {
			return target{}, err
		}
		dir = filepath.Join(base, Command)
	}
	if file == "" {
		file = filepath.Join(dir, "config.yaml")
	}
	// The service manager starts it in another directory.
	dir, err := filepath.Abs(dir)
	if err != nil {
		return target{}, err
	}
	file, err = filepath.Abs(file)
	return target{dir: dir, file: file}, err
}

// isElevated tells whether this process has administrator privileges; a variable for the tests.
var isElevated = elevate.IsElevated

// check refuses t when it is to run with administrator privileges, and somebody without them can change it.
func (t target) check() error {
	if !isElevated() {
		return nil
	}
	for _, path := range []string{t.dir, t.file} {
		if err := Guard(path); err != nil {
			return fmt.Errorf("it would run with administrator privileges what others can change: %w", err)
		}
	}
	return nil
}

// serve has run run t until a signal.
func serve(t target, run func(context.Context, target, <-chan struct{}, io.Writer) error) error {
	// First thing, as SIGHUP ends a process that does not ask for it.
	reloads, stopReloads, err := reload.Notify()
	if err != nil {
		return err
	}
	defer stopReloads()
	if os.Getenv("GOGC") == "" {
		// To keep the memory a burst of traffic takes down.
		debug.SetGCPercent(50)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	return run(ctx, t, reloads, os.Stderr)
}

// run runs t until ctx ends, logging to output, and reads it again on each of reloads. Only the first configuration that
// is refused ends it.
func run(ctx context.Context, t target, reloads <-chan struct{}, output io.Writer) error {
	if err := t.check(); err != nil {
		return err
	}
	handler := slog.NewTextHandler(output, nil)
	runtime, err := bored.Start(bored.Options{Dir: t.dir, Config: t.file, Log: handler})
	if err != nil {
		return err
	}
	defer runtime.Stop()
	logger := slog.New(handler)
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-reloads:
			err := t.check()
			if err == nil {
				err = runtime.Reload()
			}
			if err != nil {
				logger.Error("Reload the configuration", "err", err)
			} else {
				logger.Info("Reloaded the configuration", "file", t.file)
			}
		}
	}
}
