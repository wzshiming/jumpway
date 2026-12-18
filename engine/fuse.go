package engine

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"github.com/wzshiming/bridge"
	"github.com/wzshiming/jumpway/config"
	"github.com/wzshiming/jumpway/i18n"
	"github.com/wzshiming/jumpway/log"
	"github.com/wzshiming/jumpway/tunproxy"
	"github.com/wzshiming/netflow"
	"github.com/wzshiming/netflow/rule"
	"github.com/wzshiming/permuteproxy"
	"github.com/wzshiming/tproxy"
	tproxyelevated "github.com/wzshiming/tproxy/elevated"
)

// The fuse of the TUN or TPROXY entry is what the entry does while it is on but not up: before it first comes up, while a
// reload restarts it, and after it fails until it is back, as the config sets it for each (config.TUN.Fuse and
// config.TPROXY.Fuse). Its behavior block, the one there is, keeps the traffic of the entry from leaving this machine
// directly then. The block is a capture of the packet filter of the TPROXY entry, in the same helper with administrator
// privileges, whose rules are those of the entry with every capture rule a reject rule: the packet filter refuses what
// the entry would capture and lets through what the entry lets through, and JumpWay's own sockets leave through the
// helper, out of the block, see blockEscape.
//
// The TPROXY entry and the block are one helper: the entry takes the helper of the block as it starts, its rules changed
// to the entry's in place, and gives it back as it stops, its rules changed to the block's, so that the traffic is never
// without rules in between, see lend. The TUN entry is no capture of the packet filter: the block gives way once the TUN
// is up, and comes back before a TUN that a reload restarts stops, see hold.
var (
	// fuseHoldTimeout bounds how long a reload waits for the block before it stops a TUN.
	fuseHoldTimeout = 5 * time.Second
	// fuseCloseTimeout bounds how long the block waits for the helper to remove its rules.
	fuseCloseTimeout = 10 * time.Second
)

// fuse holds the helper of the packet filter that the block and the TPROXY entry share, see the comment above.
type fuse struct {
	// ctx is that of every helper, which outlives the rule of the TPROXY entry, and cancel ends it once the engine stops.
	ctx    context.Context
	cancel context.CancelFunc
	// changed is told of every change of what state reports.
	changed func()
	// escape is the Escape of every helper, the one the TPROXY entry has JumpWay's sockets leave its capture through.
	escape *tproxyelevated.Escape
	// tunUp tells that the TUN entry is up: the block gives way to it, and JumpWay's own sockets leave through the
	// bypass of the TUN, see blockEscape.
	tunUp atomic.Bool

	// op is held by whatever starts, changes or closes the helper, one at a time.
	op chan struct{}
	// wake wakes loop, which keeps the block as wanted; loopOnce starts loop, which wg waits for.
	wake     chan struct{}
	loopOnce sync.Once

	mu sync.Mutex
	// on tells that the block is wanted while no entry is up: the fuse is on with an entry its rule carries.
	on bool
	// block is the capture of the block, blockKey tells two apart, and run runs its helper, see Engine.runTPROXY.
	block    tproxy.Config
	blockKey string
	run      func(ctx context.Context, args []string, out io.Writer, run tproxyelevated.RunFunc) error
	// holding tells that a TUN about to stop wants the block before it goes, see hold.
	holding bool
	// helper is the running helper, nil when none runs; lent tells that the TPROXY entry holds it, and helperKey is
	// the blockKey of the rules it holds otherwise.
	helper    *filterHelper
	lent      bool
	helperKey string
	// attempt counts the failures in a row of the block to start, retry is the timer of the next start, err why the
	// last failed, and stuck tells that it does not start again by itself until set is called, as when the user
	// declined the privileges.
	attempt int
	retry   *time.Timer
	err     error
	stuck   bool
	// stopped tells that the engine stopped: nothing starts any more.
	stopped bool
	// starting cancels the start of a helper under way, for stop.
	starting context.CancelFunc
}

// newFuse is the fuse of the helpers that share escape; changed is told of every change of its state.
func newFuse(escape *tproxyelevated.Escape, changed func()) *fuse {
	ctx, cancel := context.WithCancel(context.Background())
	return &fuse{ctx: ctx, cancel: cancel, changed: changed, escape: escape, op: make(chan struct{}, 1), wake: make(chan struct{}, 1)}
}

// fuseStatus is what the user interfaces show of the fuse.
type fuseStatus struct {
	// Blocking tells that the block holds: an entry is on but not up, and the packet filter refuses what it captures.
	Blocking bool
	// Err is why the block does not hold while it is wanted.
	Err error
}

// state is what the user interfaces show of fu.
func (fu *fuse) state() fuseStatus {
	fu.mu.Lock()
	defer fu.mu.Unlock()
	state := fuseStatus{Blocking: fu.helper != nil && !fu.lent && !fu.helper.stopped() && !fu.tunUp.Load()}
	// The TPROXY entry that holds the helper is up: nothing is to be blocked.
	if fu.wanted() && !state.Blocking && !fu.lent {
		state.Err = fu.err
	}
	return state
}

// wanted tells that the block is to hold now; call it with mu held.
func (fu *fuse) wanted() bool {
	return fu.on && !fu.stopped && (!fu.tunUp.Load() || fu.holding)
}

// set has the block of the rules of block, run by run, hold while on and no entry is up, or never without on. A block
// that failed for good, as when the user declined the privileges, is tried again. The block changes on loop.
func (fu *fuse) set(on bool, block tproxy.Config, run func(context.Context, []string, io.Writer, tproxyelevated.RunFunc) error, wg *sync.WaitGroup) {
	key := blockKey(block)
	fu.mu.Lock()
	if on != fu.on || key != fu.blockKey {
		fu.attempt = 0
		fu.err = nil
	}
	fu.stuck = false
	fu.on, fu.block, fu.blockKey, fu.run = on, block, key, run
	fu.mu.Unlock()
	fu.loopOnce.Do(func() { wg.Go(fu.loop) })
	fu.kick()
}

// blockKey tells two blocks apart.
func blockKey(block tproxy.Config) string {
	key, _ := json.Marshal(block)
	return string(key)
}

// kick wakes loop.
func (fu *fuse) kick() {
	select {
	case fu.wake <- struct{}{}:
	default:
	}
}

// setTUNUp tells that the TUN entry is up, or that it is down: the block gives way to a TUN that is up.
func (fu *fuse) setTUNUp(up bool) {
	fu.mu.Lock()
	fu.tunUp.Store(up)
	if !up {
		fu.holding = false
	}
	fu.mu.Unlock()
	fu.kick()
	fu.changed()
}

// hold has the block hold before the TUN that is up stops, as a reload restarts it, and waits for it for
// fuseHoldTimeout at most; it does nothing without a TUN that is up or a block that is wanted. setTUNUp(false)
// ends it.
func (fu *fuse) hold() {
	fu.mu.Lock()
	if !fu.on || fu.stopped || !fu.tunUp.Load() {
		fu.mu.Unlock()
		return
	}
	fu.holding = true
	fu.mu.Unlock()
	fu.kick()
	deadline := time.Now().Add(fuseHoldTimeout)
	for time.Now().Before(deadline) {
		fu.mu.Lock()
		held := fu.helper != nil && !fu.lent && !fu.helper.stopped() && fu.helperKey == fu.blockKey
		failed := !fu.holding || fu.stuck || fu.err != nil
		fu.mu.Unlock()
		if held || failed {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	log.Warn(i18n.Fuse()+": the block is not up yet, stopping TUN all the same", "waited", fuseHoldTimeout)
}

// stop closes the helper, unless the TPROXY entry holds it, which gives it back to be closed, and starts nothing any more.
func (fu *fuse) stop() {
	fu.mu.Lock()
	fu.stopped = true
	if fu.retry != nil {
		fu.retry.Stop()
	}
	if fu.starting != nil {
		fu.starting()
	}
	fu.mu.Unlock()
	fu.kick()
}

// loop keeps the block as wanted, until the engine stopped and the helper is closed.
func (fu *fuse) loop() {
	defer fu.cancel()
	for range fu.wake {
		if fu.reconcile() {
			return
		}
	}
}

// acquire takes op, unless ctx ends first.
func (fu *fuse) acquire(ctx context.Context) error {
	select {
	case fu.op <- struct{}{}:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (fu *fuse) release() { <-fu.op }

// reconcile starts, changes or closes the helper of the block as wanted, unless the TPROXY entry holds it. done tells
// that the engine stopped and nothing is left to close.
func (fu *fuse) reconcile() (done bool) {
	_ = fu.acquire(context.Background())
	defer fu.release()
	fu.mu.Lock()
	fu.dropStopped()
	h, lent := fu.helper, fu.lent
	wanted, stuck, stopped := fu.wanted(), fu.stuck, fu.stopped
	block, key, current, run := fu.block, fu.blockKey, fu.helperKey, fu.run
	fu.mu.Unlock()
	switch {
	case lent:
		// The TPROXY entry gives it back once it stops.
		return false
	case h != nil && !wanted:
		fu.close(h)
	case h != nil && !h.takes(block):
		// The backend of a capture cannot change: a block of another is opened anew.
		fu.close(h)
		fu.kick()
	case h != nil && current != key:
		ctx, cancel := context.WithTimeout(fu.ctx, captureUpdateTimeout)
		err := h.capture.Update(ctx, block)
		cancel()
		if err != nil {
			log.Warn(i18n.Fuse()+": update failed, reopening", "err", err)
			fu.close(h)
			fu.kick()
			return false
		}
		fu.mu.Lock()
		fu.helperKey = key
		fu.mu.Unlock()
		log.Info(i18n.Fuse() + " updated")
	case h == nil && wanted && !stuck:
		fu.startBlock(block, key, run)
	}
	fu.mu.Lock()
	defer fu.mu.Unlock()
	return stopped && fu.helper == nil
}

// startBlock starts the helper of the block of key; a failure starts it again after a delay, unless the start does not
// retry. Call it with op held.
func (fu *fuse) startBlock(block tproxy.Config, key string, run func(context.Context, []string, io.Writer, tproxyelevated.RunFunc) error) {
	h, err := fu.open(fu.ctx, block, run, nil)
	fu.mu.Lock()
	if err == nil {
		fu.helper, fu.lent, fu.helperKey = h, false, key
		fu.attempt, fu.err = 0, nil
		fu.mu.Unlock()
		log.Info(i18n.Fuse()+" blocking", "backend", h.capture.Backend)
		fu.kick()
		fu.changed()
		return
	}
	if fu.stopped {
		fu.mu.Unlock()
		return
	}
	fu.err = err
	var attempt int
	var delay time.Duration
	if retriesCapture(err) {
		fu.attempt++
		attempt = fu.attempt
		delay = retryDelay(attempt, captureRetryFirst, captureRetryMax)
		if fu.retry != nil {
			fu.retry.Stop()
		}
		fu.retry = time.AfterFunc(delay, fu.kick)
	} else {
		fu.stuck = true
	}
	fu.mu.Unlock()
	if attempt <= 1 {
		log.Error(err, i18n.FuseFailed(), "attempt", attempt, "backoff", delay)
	} else {
		log.Warn(i18n.FuseFailed(), "err", err, "attempt", attempt, "backoff", delay)
	}
	fu.changed()
}

// dropStopped forgets a helper that stopped by itself, as when its process died; call it with mu held.
func (fu *fuse) dropStopped() {
	if fu.helper != nil && !fu.lent && fu.helper.stopped() {
		log.Warn(i18n.Fuse()+" stopped", "err", fu.helper.err)
		fu.helper = nil
	}
}

// close closes h, the helper, waiting for it to remove its rules, and forgets it. Call it with op held.
func (fu *fuse) close(h *filterHelper) {
	h.close()
	fu.mu.Lock()
	if fu.helper == h {
		fu.helper, fu.lent, fu.helperKey = nil, false, ""
	}
	fu.mu.Unlock()
	log.Info(i18n.Fuse() + " released")
	fu.changed()
}

// open starts a helper of the capture of cfg, run by run, in ctx, whose flows go to handler, none refusing them.
func (fu *fuse) open(ctx context.Context, cfg tproxy.Config, run func(context.Context, []string, io.Writer, tproxyelevated.RunFunc) error, lessee *lessee) (*filterHelper, error) {
	ctx, cancel := context.WithCancel(ctx)
	fu.mu.Lock()
	if fu.stopped {
		fu.mu.Unlock()
		cancel()
		return nil, errFuseStopped
	}
	fu.starting = cancel
	fu.mu.Unlock()
	defer func() {
		fu.mu.Lock()
		fu.starting = nil
		fu.mu.Unlock()
	}()
	h := &filterHelper{backend: cfg.Backend, cancel: cancel, done: make(chan struct{})}
	opts := tunproxy.TProxyOptions{Config: cfg, Run: run, Escape: fu.escape, Handler: h, Log: h.logLine}
	if lessee != nil {
		h.lend(lessee)
		opts.Flows = lessee.flows
	}
	c, err := startTPROXYCapture(ctx, opts)
	if err != nil {
		cancel()
		return nil, err
	}
	h.capture = c
	go func() {
		h.err = c.Wait()
		close(h.done)
		fu.kick()
		fu.changed()
	}()
	return h, nil
}

// errFuseStopped is the error of a helper asked for once the engine stopped.
var errFuseStopped = errors.New("the engine stopped")

// lessee is the TPROXY entry that holds the helper: what serves its flows and logs what the helper logs.
type lessee struct {
	flows   tunproxy.Options
	handler netflow.Handler
	log     func(line string)
}

// lend has the helper capture what cfg describes for the TPROXY entry, whose flows lessee serves: the helper of the
// block, its rules changed to cfg in place, or a helper started for it, run by run, which outlives ctx to be given back.
// The entry gives it back with giveBack once it stops.
func (fu *fuse) lend(ctx context.Context, cfg tproxy.Config, run func(context.Context, []string, io.Writer, tproxyelevated.RunFunc) error, lessee *lessee) (*filterHelper, error) {
	if err := fu.acquire(ctx); err != nil {
		return nil, err
	}
	defer fu.release()
	fu.mu.Lock()
	fu.dropStopped()
	h := fu.helper
	fu.mu.Unlock()
	if h != nil && !h.takes(cfg) {
		// The backend of a capture cannot change: the entry gets a helper of its own.
		fu.close(h)
		h = nil
	}
	if h != nil {
		if err := h.capture.Update(ctx, cfg); err != nil {
			return nil, err
		}
		h.lend(lessee)
		fu.mu.Lock()
		fu.lent = true
		fu.mu.Unlock()
		log.Info(i18n.Fuse() + " handed over to TPROXY")
		fu.changed()
		return h, nil
	}
	// The start ends with ctx, the helper does not: it is given back once the entry stops.
	stop := context.AfterFunc(ctx, func() {
		fu.mu.Lock()
		if fu.starting != nil {
			fu.starting()
		}
		fu.mu.Unlock()
	})
	h, err := fu.open(fu.ctx, cfg, run, lessee)
	if !stop() {
		if err == nil {
			h.close()
		}
		// The block holds again, as wanted, without the entry.
		fu.kick()
		return nil, ctx.Err()
	}
	if err != nil {
		fu.kick()
		return nil, err
	}
	fu.mu.Lock()
	fu.helper, fu.lent, fu.helperKey = h, true, ""
	fu.mu.Unlock()
	fu.changed()
	return h, nil
}

// giveBack takes back h, the helper lend gave the TPROXY entry that stopped: its rules become the block's while the
// block is wanted, and it is closed otherwise.
func (fu *fuse) giveBack(h *filterHelper) {
	_ = fu.acquire(context.Background())
	defer fu.release()
	h.lend(nil)
	fu.mu.Lock()
	if fu.helper != h {
		fu.mu.Unlock()
		h.close()
		return
	}
	fu.lent = false
	wanted := fu.on && !fu.stopped
	block, key := fu.block, fu.blockKey
	fu.mu.Unlock()
	if wanted && !h.stopped() && h.takes(block) {
		ctx, cancel := context.WithTimeout(fu.ctx, captureUpdateTimeout)
		err := h.capture.Update(ctx, block)
		cancel()
		if err == nil {
			fu.mu.Lock()
			fu.helperKey = key
			// It holds with the privileges a failed start of its own may have lacked.
			fu.stuck, fu.err, fu.attempt = false, nil, 0
			fu.mu.Unlock()
			log.Info(i18n.Fuse()+" blocking", "backend", h.capture.Backend)
			fu.changed()
			return
		}
		log.Warn(i18n.Fuse()+": update failed, reopening", "err", err)
	}
	fu.close(h)
	fu.kick()
}

// filterHelper is a capture of the packet filter in its helper, the block or the TPROXY entry's capture.
type filterHelper struct {
	capture *tproxyelevated.Capture
	// backend is the backend the capture was opened with, as its config names it.
	backend string
	cancel  context.CancelFunc
	// lessee is the TPROXY entry that holds the helper, nil when none does: its flows are refused then.
	lessee atomic.Pointer[lessee]
	// done is closed once the capture stopped, err why.
	done chan struct{}
	err  error
}

// takes tells that the capture can take the rules of cfg in place: those of the backend it was opened with.
func (h *filterHelper) takes(cfg tproxy.Config) bool { return h.backend == cfg.Backend }

// lend has the flows of the helper served by l, or refused for nil.
func (h *filterHelper) lend(l *lessee) { h.lessee.Store(l) }

// ServeFlow serves f with the handler of the lessee, and refuses it without one.
func (h *filterHelper) ServeFlow(ctx context.Context, f netflow.Flow) {
	if l := h.lessee.Load(); l != nil {
		l.handler.ServeFlow(ctx, f)
		return
	}
	f.Reject()
}

// logLine logs a line the helper logs, as the TPROXY entry's while it holds it.
func (h *filterHelper) logLine(line string) {
	if l := h.lessee.Load(); l != nil {
		l.log(line)
		return
	}
	log.Info(i18n.Fuse(), "log", line)
}

// stopped tells that the capture stopped.
func (h *filterHelper) stopped() bool {
	select {
	case <-h.done:
		return true
	default:
		return false
	}
}

// wait waits for ctx to end, returning its error, or for the capture to stop, returning why.
func (h *filterHelper) wait(ctx context.Context) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-h.done:
		if h.err == nil {
			return errors.New("the capture stopped")
		}
		return h.err
	}
}

// close stops the capture and waits for its helper to remove the rules, for fuseCloseTimeout at most.
func (h *filterHelper) close() {
	closed := make(chan struct{})
	go func() {
		defer close(closed)
		if err := h.capture.Close(); err != nil && !errors.Is(err, context.Canceled) && !h.stopped() {
			log.Warn(i18n.Fuse()+": close", "err", err)
		}
	}()
	select {
	case <-closed:
	case <-time.After(fuseCloseTimeout):
		log.Warn(i18n.Fuse()+": close timed out", "waited", fuseCloseTimeout)
	}
	h.cancel()
	<-h.done
}

// fuseBlock is the capture of the block of the entry of kind its plan describes: the rules of the entry with every
// capture rule a reject rule, which keeps no name, through backend. ok is false when the rules reject nothing.
func fuseBlock(kind captureKind, plan capturePlan, backend string) (_ tproxy.Config, ok bool) {
	rules, sets := kind.rules(plan)
	if kind.mode == tproxyKind.mode {
		backend = plan.tproxy.Backend
	}
	block := tproxy.Config{Backend: backend, Sets: sets, Rules: make([]rule.Rule, 0, len(rules))}
	for _, r := range rules {
		if r.Action == rule.Capture {
			r.Action, r.Name = rule.Reject, ""
		}
		block.Rules = append(block.Rules, r)
	}
	ok = slices.ContainsFunc(block.Rules, func(r rule.Rule) bool { return r.Action == rule.Reject })
	return block, ok
}

// blockEscape is base with its TCP and UDP sockets opened through the helper of the block while it holds and the TUN
// is not up, out of the block, and through base otherwise.
func (fu *fuse) blockEscape(base permuteproxy.Network) permuteproxy.Network {
	return localBase{Network: base, dialer: escapeDialer{fuse: fu, next: base}, packet: escapeListener{fuse: fu, next: base}}
}

// escapePackets is next with its UDP sockets opened through the helper of the block while it holds and the TUN is not
// up, see blockEscape.
func (fu *fuse) escapePackets(next netflow.PacketListener) netflow.PacketListener {
	return escapeListener{fuse: fu, next: next}
}

// escaping tells that JumpWay's own sockets leave through the helper: the block holds, or is about to, and no TUN is up,
// whose bypass they leave through otherwise. The TPROXY entry has them leave through the helper itself, see tproxyBase.
func (fu *fuse) escaping() bool { return fu.escape.Relayed() && !fu.tunUp.Load() }

// escapeDialer dials through the helper of fu while it escapes, see escaping, and through next otherwise.
type escapeDialer struct {
	fuse *fuse
	next bridge.Dialer
}

func (d escapeDialer) DialContext(ctx context.Context, network, address string) (net.Conn, error) {
	if d.fuse.escaping() {
		return d.fuse.escape.DialContext(ctx, network, address)
	}
	return d.next.DialContext(ctx, network, address)
}

// escapeListener opens UDP sockets through the helper of fu while it escapes, see escaping, and through next otherwise.
type escapeListener struct {
	fuse *fuse
	next bridge.ListenPacketConfig
}

func (l escapeListener) ListenPacket(ctx context.Context, network, address string) (net.PacketConn, error) {
	if l.fuse.escaping() {
		return l.fuse.escape.ListenPacket(ctx, network, address)
	}
	return l.next.ListenPacket(ctx, network, address)
}

// applyFuse has the block of the fuse follow conf, whose capture the reload selected: it holds while the fuse of that
// entry blocks (config.Fuse.Block) and the entry its rule carries is not up, with the rules of plan, that of the entry.
func (e *Engine) applyFuse(conf *config.Config, capture reloadCapture, plan capturePlan) {
	e.mu.Lock()
	e.tunFuse, e.tproxyFuse = conf.TUN.Fuse, conf.TPROXY.Fuse
	e.mu.Unlock()
	on := capture.rule != "" && tproxySupported && fuseOf(capture.kind, conf).Block
	var block tproxy.Config
	if on {
		block, on = fuseBlock(capture.kind, plan, conf.TPROXY.Backend)
	}
	e.fuse().set(on, block, e.runTPROXY, &e.wg)
}

// fuseOf is the fuse conf sets for the entry of kind.
func fuseOf(kind captureKind, conf *config.Config) config.Fuse {
	if kind.mode == tproxyKind.mode {
		return conf.TPROXY.Fuse
	}
	return conf.TUN.Fuse
}
