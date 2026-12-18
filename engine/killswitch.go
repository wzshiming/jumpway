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

// The kill switch keeps the traffic of the TUN or TPROXY entry from leaving this machine directly while the entry is on
// but not up: before it first comes up, while a reload restarts it, and after it fails until it is back. Its block is a
// capture of the packet filter of the TPROXY entry, in the same helper with administrator privileges, whose rules are
// those of the entry with every capture rule a reject rule: the packet filter refuses what the entry would capture and
// lets through what the entry lets through, and JumpWay's own sockets leave through the helper, out of the block, see
// blockEscape.
//
// The TPROXY entry and the block are one helper: the entry takes the helper of the block as it starts, its rules changed
// to the entry's in place, and gives it back as it stops, its rules changed to the block's, so that the traffic is never
// without rules in between, see lend. The TUN entry is no capture of the packet filter: the block gives way once the TUN
// is up, and comes back before a TUN that a reload restarts stops, see hold.
var (
	// killSwitchHoldTimeout bounds how long a reload waits for the block before it stops a TUN.
	killSwitchHoldTimeout = 5 * time.Second
	// killSwitchCloseTimeout bounds how long the block waits for the helper to remove its rules.
	killSwitchCloseTimeout = 10 * time.Second
)

// killSwitch holds the helper of the packet filter that the block and the TPROXY entry share, see the comment above.
type killSwitch struct {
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
	// on tells that the block is wanted while no entry is up: the kill switch is on with an entry its rule carries.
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

// newKillSwitch is the kill switch of the helpers that share escape; changed is told of every change of its state.
func newKillSwitch(escape *tproxyelevated.Escape, changed func()) *killSwitch {
	ctx, cancel := context.WithCancel(context.Background())
	return &killSwitch{ctx: ctx, cancel: cancel, changed: changed, escape: escape, op: make(chan struct{}, 1), wake: make(chan struct{}, 1)}
}

// killSwitchState is what the user interfaces show of the kill switch.
type killSwitchState struct {
	// Blocking tells that the block holds: an entry is on but not up, and the packet filter refuses what it captures.
	Blocking bool
	// Err is why the block does not hold while it is wanted.
	Err error
}

// state is what the user interfaces show of k.
func (k *killSwitch) state() killSwitchState {
	k.mu.Lock()
	defer k.mu.Unlock()
	state := killSwitchState{Blocking: k.helper != nil && !k.lent && !k.helper.stopped() && !k.tunUp.Load()}
	// The TPROXY entry that holds the helper is up: nothing is to be blocked.
	if k.wanted() && !state.Blocking && !k.lent {
		state.Err = k.err
	}
	return state
}

// wanted tells that the block is to hold now; call it with mu held.
func (k *killSwitch) wanted() bool {
	return k.on && !k.stopped && (!k.tunUp.Load() || k.holding)
}

// set has the block of the rules of block, run by run, hold while on and no entry is up, or never without on. A block
// that failed for good, as when the user declined the privileges, is tried again. The block changes on loop.
func (k *killSwitch) set(on bool, block tproxy.Config, run func(context.Context, []string, io.Writer, tproxyelevated.RunFunc) error, wg *sync.WaitGroup) {
	key := blockKey(block)
	k.mu.Lock()
	if on != k.on || key != k.blockKey {
		k.attempt = 0
		k.err = nil
	}
	k.stuck = false
	k.on, k.block, k.blockKey, k.run = on, block, key, run
	k.mu.Unlock()
	k.loopOnce.Do(func() { wg.Go(k.loop) })
	k.kick()
}

// blockKey tells two blocks apart.
func blockKey(block tproxy.Config) string {
	key, _ := json.Marshal(block)
	return string(key)
}

// kick wakes loop.
func (k *killSwitch) kick() {
	select {
	case k.wake <- struct{}{}:
	default:
	}
}

// setTUNUp tells that the TUN entry is up, or that it is down: the block gives way to a TUN that is up.
func (k *killSwitch) setTUNUp(up bool) {
	k.mu.Lock()
	k.tunUp.Store(up)
	if !up {
		k.holding = false
	}
	k.mu.Unlock()
	k.kick()
	k.changed()
}

// hold has the block hold before the TUN that is up stops, as a reload restarts it, and waits for it for
// killSwitchHoldTimeout at most; it does nothing without a TUN that is up or a block that is wanted. setTUNUp(false)
// ends it.
func (k *killSwitch) hold() {
	k.mu.Lock()
	if !k.on || k.stopped || !k.tunUp.Load() {
		k.mu.Unlock()
		return
	}
	k.holding = true
	k.mu.Unlock()
	k.kick()
	deadline := time.Now().Add(killSwitchHoldTimeout)
	for time.Now().Before(deadline) {
		k.mu.Lock()
		held := k.helper != nil && !k.lent && !k.helper.stopped() && k.helperKey == k.blockKey
		failed := !k.holding || k.stuck || k.err != nil
		k.mu.Unlock()
		if held || failed {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	log.Warn(i18n.KillSwitch()+": the block is not up yet, stopping TUN all the same", "waited", killSwitchHoldTimeout)
}

// stop closes the helper, unless the TPROXY entry holds it, which gives it back to be closed, and starts nothing any more.
func (k *killSwitch) stop() {
	k.mu.Lock()
	k.stopped = true
	if k.retry != nil {
		k.retry.Stop()
	}
	if k.starting != nil {
		k.starting()
	}
	k.mu.Unlock()
	k.kick()
}

// loop keeps the block as wanted, until the engine stopped and the helper is closed.
func (k *killSwitch) loop() {
	defer k.cancel()
	for range k.wake {
		if k.reconcile() {
			return
		}
	}
}

// acquire takes op, unless ctx ends first.
func (k *killSwitch) acquire(ctx context.Context) error {
	select {
	case k.op <- struct{}{}:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (k *killSwitch) release() { <-k.op }

// reconcile starts, changes or closes the helper of the block as wanted, unless the TPROXY entry holds it. done tells
// that the engine stopped and nothing is left to close.
func (k *killSwitch) reconcile() (done bool) {
	_ = k.acquire(context.Background())
	defer k.release()
	k.mu.Lock()
	k.dropStopped()
	h, lent := k.helper, k.lent
	wanted, stuck, stopped := k.wanted(), k.stuck, k.stopped
	block, key, current, run := k.block, k.blockKey, k.helperKey, k.run
	k.mu.Unlock()
	switch {
	case lent:
		// The TPROXY entry gives it back once it stops.
		return false
	case h != nil && !wanted:
		k.close(h)
	case h != nil && !h.takes(block):
		// The backend of a capture cannot change: a block of another is opened anew.
		k.close(h)
		k.kick()
	case h != nil && current != key:
		ctx, cancel := context.WithTimeout(k.ctx, captureUpdateTimeout)
		err := h.capture.Update(ctx, block)
		cancel()
		if err != nil {
			log.Warn(i18n.KillSwitch()+": update failed, reopening", "err", err)
			k.close(h)
			k.kick()
			return false
		}
		k.mu.Lock()
		k.helperKey = key
		k.mu.Unlock()
		log.Info(i18n.KillSwitch() + " updated")
	case h == nil && wanted && !stuck:
		k.startBlock(block, key, run)
	}
	k.mu.Lock()
	defer k.mu.Unlock()
	return stopped && k.helper == nil
}

// startBlock starts the helper of the block of key; a failure starts it again after a delay, unless the start does not
// retry. Call it with op held.
func (k *killSwitch) startBlock(block tproxy.Config, key string, run func(context.Context, []string, io.Writer, tproxyelevated.RunFunc) error) {
	h, err := k.open(k.ctx, block, run, nil)
	k.mu.Lock()
	if err == nil {
		k.helper, k.lent, k.helperKey = h, false, key
		k.attempt, k.err = 0, nil
		k.mu.Unlock()
		log.Info(i18n.KillSwitch()+" blocking", "backend", h.capture.Backend)
		k.kick()
		k.changed()
		return
	}
	if k.stopped {
		k.mu.Unlock()
		return
	}
	k.err = err
	var attempt int
	var delay time.Duration
	if retriesCapture(err) {
		k.attempt++
		attempt = k.attempt
		delay = retryDelay(attempt, captureRetryFirst, captureRetryMax)
		if k.retry != nil {
			k.retry.Stop()
		}
		k.retry = time.AfterFunc(delay, k.kick)
	} else {
		k.stuck = true
	}
	k.mu.Unlock()
	if attempt <= 1 {
		log.Error(err, i18n.KillSwitchFailed(), "attempt", attempt, "backoff", delay)
	} else {
		log.Warn(i18n.KillSwitchFailed(), "err", err, "attempt", attempt, "backoff", delay)
	}
	k.changed()
}

// dropStopped forgets a helper that stopped by itself, as when its process died; call it with mu held.
func (k *killSwitch) dropStopped() {
	if k.helper != nil && !k.lent && k.helper.stopped() {
		log.Warn(i18n.KillSwitch()+" stopped", "err", k.helper.err)
		k.helper = nil
	}
}

// close closes h, the helper, waiting for it to remove its rules, and forgets it. Call it with op held.
func (k *killSwitch) close(h *filterHelper) {
	h.close()
	k.mu.Lock()
	if k.helper == h {
		k.helper, k.lent, k.helperKey = nil, false, ""
	}
	k.mu.Unlock()
	log.Info(i18n.KillSwitch() + " released")
	k.changed()
}

// open starts a helper of the capture of cfg, run by run, in ctx, whose flows go to handler, none refusing them.
func (k *killSwitch) open(ctx context.Context, cfg tproxy.Config, run func(context.Context, []string, io.Writer, tproxyelevated.RunFunc) error, lessee *lessee) (*filterHelper, error) {
	ctx, cancel := context.WithCancel(ctx)
	k.mu.Lock()
	if k.stopped {
		k.mu.Unlock()
		cancel()
		return nil, errKillSwitchStopped
	}
	k.starting = cancel
	k.mu.Unlock()
	defer func() {
		k.mu.Lock()
		k.starting = nil
		k.mu.Unlock()
	}()
	h := &filterHelper{backend: cfg.Backend, cancel: cancel, done: make(chan struct{})}
	opts := tunproxy.TProxyOptions{Config: cfg, Run: run, Escape: k.escape, Handler: h, Log: h.logLine}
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
		k.kick()
		k.changed()
	}()
	return h, nil
}

// errKillSwitchStopped is the error of a helper asked for once the engine stopped.
var errKillSwitchStopped = errors.New("the engine stopped")

// lessee is the TPROXY entry that holds the helper: what serves its flows and logs what the helper logs.
type lessee struct {
	flows   tunproxy.Options
	handler netflow.Handler
	log     func(line string)
}

// lend has the helper capture what cfg describes for the TPROXY entry, whose flows lessee serves: the helper of the
// block, its rules changed to cfg in place, or a helper started for it, run by run, which outlives ctx to be given back.
// The entry gives it back with giveBack once it stops.
func (k *killSwitch) lend(ctx context.Context, cfg tproxy.Config, run func(context.Context, []string, io.Writer, tproxyelevated.RunFunc) error, lessee *lessee) (*filterHelper, error) {
	if err := k.acquire(ctx); err != nil {
		return nil, err
	}
	defer k.release()
	k.mu.Lock()
	k.dropStopped()
	h := k.helper
	k.mu.Unlock()
	if h != nil && !h.takes(cfg) {
		// The backend of a capture cannot change: the entry gets a helper of its own.
		k.close(h)
		h = nil
	}
	if h != nil {
		if err := h.capture.Update(ctx, cfg); err != nil {
			return nil, err
		}
		h.lend(lessee)
		k.mu.Lock()
		k.lent = true
		k.mu.Unlock()
		log.Info(i18n.KillSwitch() + " handed over to TPROXY")
		k.changed()
		return h, nil
	}
	// The start ends with ctx, the helper does not: it is given back once the entry stops.
	stop := context.AfterFunc(ctx, func() {
		k.mu.Lock()
		if k.starting != nil {
			k.starting()
		}
		k.mu.Unlock()
	})
	h, err := k.open(k.ctx, cfg, run, lessee)
	if !stop() {
		if err == nil {
			h.close()
		}
		// The block holds again, as wanted, without the entry.
		k.kick()
		return nil, ctx.Err()
	}
	if err != nil {
		k.kick()
		return nil, err
	}
	k.mu.Lock()
	k.helper, k.lent, k.helperKey = h, true, ""
	k.mu.Unlock()
	k.changed()
	return h, nil
}

// giveBack takes back h, the helper lend gave the TPROXY entry that stopped: its rules become the block's while the
// block is wanted, and it is closed otherwise.
func (k *killSwitch) giveBack(h *filterHelper) {
	_ = k.acquire(context.Background())
	defer k.release()
	h.lend(nil)
	k.mu.Lock()
	if k.helper != h {
		k.mu.Unlock()
		h.close()
		return
	}
	k.lent = false
	wanted := k.on && !k.stopped
	block, key := k.block, k.blockKey
	k.mu.Unlock()
	if wanted && !h.stopped() && h.takes(block) {
		ctx, cancel := context.WithTimeout(k.ctx, captureUpdateTimeout)
		err := h.capture.Update(ctx, block)
		cancel()
		if err == nil {
			k.mu.Lock()
			k.helperKey = key
			// It holds with the privileges a failed start of its own may have lacked.
			k.stuck, k.err, k.attempt = false, nil, 0
			k.mu.Unlock()
			log.Info(i18n.KillSwitch()+" blocking", "backend", h.capture.Backend)
			k.changed()
			return
		}
		log.Warn(i18n.KillSwitch()+": update failed, reopening", "err", err)
	}
	k.close(h)
	k.kick()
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
	log.Info(i18n.KillSwitch(), "log", line)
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

// close stops the capture and waits for its helper to remove the rules, for killSwitchCloseTimeout at most.
func (h *filterHelper) close() {
	closed := make(chan struct{})
	go func() {
		defer close(closed)
		if err := h.capture.Close(); err != nil && !errors.Is(err, context.Canceled) && !h.stopped() {
			log.Warn(i18n.KillSwitch()+": close", "err", err)
		}
	}()
	select {
	case <-closed:
	case <-time.After(killSwitchCloseTimeout):
		log.Warn(i18n.KillSwitch()+": close timed out", "waited", killSwitchCloseTimeout)
	}
	h.cancel()
	<-h.done
}

// killSwitchBlock is the capture of the block of the entry of kind its plan describes: the rules of the entry with every
// capture rule a reject rule, which keeps no name, through backend. ok is false when the rules reject nothing.
func killSwitchBlock(kind captureKind, plan capturePlan, backend string) (_ tproxy.Config, ok bool) {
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
func (k *killSwitch) blockEscape(base permuteproxy.Network) permuteproxy.Network {
	return localBase{Network: base, dialer: escapeDialer{k: k, next: base}, packet: escapeListener{k: k, next: base}}
}

// escapePackets is next with its UDP sockets opened through the helper of the block while it holds and the TUN is not
// up, see blockEscape.
func (k *killSwitch) escapePackets(next netflow.PacketListener) netflow.PacketListener {
	return escapeListener{k: k, next: next}
}

// escaping tells that JumpWay's own sockets leave through the helper: the block holds, or is about to, and no TUN is up,
// whose bypass they leave through otherwise. The TPROXY entry has them leave through the helper itself, see tproxyBase.
func (k *killSwitch) escaping() bool { return k.escape.Relayed() && !k.tunUp.Load() }

// escapeDialer dials through the helper of k while it escapes, see escaping, and through next otherwise.
type escapeDialer struct {
	k    *killSwitch
	next bridge.Dialer
}

func (d escapeDialer) DialContext(ctx context.Context, network, address string) (net.Conn, error) {
	if d.k.escaping() {
		return d.k.escape.DialContext(ctx, network, address)
	}
	return d.next.DialContext(ctx, network, address)
}

// escapeListener opens UDP sockets through the helper of k while it escapes, see escaping, and through next otherwise.
type escapeListener struct {
	k    *killSwitch
	next bridge.ListenPacketConfig
}

func (l escapeListener) ListenPacket(ctx context.Context, network, address string) (net.PacketConn, error) {
	if l.k.escaping() {
		return l.k.escape.ListenPacket(ctx, network, address)
	}
	return l.next.ListenPacket(ctx, network, address)
}

// applyKillSwitch has the block of the kill switch follow conf, whose capture the reload selected: it holds while the
// kill switch is on and the entry its rule carries is not up, with the rules of plan, that of the entry.
func (e *Engine) applyKillSwitch(conf *config.Config, capture reloadCapture, plan capturePlan) {
	e.mu.Lock()
	e.killSwitchOn = conf.KillSwitch
	e.mu.Unlock()
	on := conf.KillSwitch && capture.rule != "" && tproxySupported
	var block tproxy.Config
	if on {
		block, on = killSwitchBlock(capture.kind, plan, conf.TPROXY.Backend)
	}
	e.killSwitch().set(on, block, e.runTPROXY, &e.wg)
}

// setKillSwitch saves on as the kill switch of the config, and reloads, which applies it; the error is the reload's,
// recorded as such.
func (e *Engine) setKillSwitch(on bool) error {
	if e.Stopped() {
		return nil
	}
	log.Info(i18n.KillSwitch(), "on", on)
	if err := e.store.SaveKillSwitch(on); err != nil {
		return e.failReload(err)
	}
	return e.reload()
}
