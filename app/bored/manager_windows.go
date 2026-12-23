package bored

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/kardianos/service"

	"github.com/wzshiming/jumpway/log"
)

// program is run, which Windows stops by a call rather than a signal.
type program struct {
	run    func(context.Context) error
	cancel context.CancelFunc
	ended  chan struct{}
}

func (p *program) Start(service.Service) error {
	ctx, cancel := context.WithCancel(context.Background())
	p.cancel, p.ended = cancel, make(chan struct{})
	go func() {
		defer close(p.ended)
		if p.run(ctx) != nil {
			// Windows starts it again.
			os.Exit(1)
		}
	}()
	return nil
}

func (p *program) Stop(service.Service) error {
	p.cancel()
	<-p.ended
	return nil
}

// lines writes to the log of this process.
type lines struct{}

func (lines) Write(p []byte) (int, error) {
	log.WriteLine(string(p))
	return len(p), nil
}

// underManager runs run until Windows stops the service, with its output, which Windows does not keep, in logs of the
// directory of t.
func underManager(_ context.Context, t target, _ io.Writer, run func(context.Context, io.Writer) error) error {
	log.DisableAlerts()
	if _, err := log.RedirectDir(filepath.Join(t.dir, "logs")); err != nil {
		return err
	}
	p := &program{run: func(ctx context.Context) error {
		err := run(ctx, lines{})
		if err != nil {
			log.WriteLine(fmt.Sprintln(Command+":", err))
		}
		return err
	}}
	svc, err := service.New(p, serviceConfig(t, false))
	if err != nil {
		return err
	}
	return svc.Run()
}
