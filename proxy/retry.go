package proxy

import (
	"context"
	"errors"
	"net"
	"time"

	"github.com/wzshiming/bridge"
	"github.com/wzshiming/netflow"
	"github.com/wzshiming/permuteproxy"
	"golang.org/x/crypto/ssh"
)

// The retry policy of the dialer a rule dials through: how often a failed dial is tried again, and the wait before
// the first retry, which doubles for each next one.
const (
	DefaultDialRetries = 3
	DefaultDialBackoff = 100 * time.Millisecond
)

type retryDialer struct {
	dialer  bridge.Dialer
	retries int
	backoff time.Duration
	onRetry func(ctx context.Context, network, address string, attempt int, err error)
}

// NewRetryDialer retries failed dials up to retries times with exponential backoff, but never an unsupported one, such
// as UDP through a hop that carries none, one a hop refused, see refusedByHop, nor one whose answer is final, see
// final.
func NewRetryDialer(dialer bridge.Dialer, retries int, backoff time.Duration, onRetry func(ctx context.Context, network, address string, attempt int, err error)) bridge.Dialer {
	return &retryDialer{
		dialer:  dialer,
		retries: retries,
		backoff: backoff,
		onRetry: onRetry,
	}
}

func (r *retryDialer) DialContext(ctx context.Context, network, address string) (net.Conn, error) {
	var errs []error
	backoff := r.backoff
	for attempt := 1; ; attempt++ {
		conn, err := r.dialer.DialContext(ctx, network, address)
		if err == nil {
			return conn, nil
		}
		errs = append(errs, err)
		if r.onRetry != nil {
			r.onRetry(ctx, network, address, attempt, err)
		}
		if ctx.Err() != nil {
			return nil, joinContextErr(errs, ctx.Err())
		}
		if attempt > r.retries || unsupported(err) || refusedByHop(err) || final(err) {
			return nil, errors.Join(errs...)
		}
		if err := sleepCtx(ctx, backoff); err != nil {
			return nil, joinContextErr(errs, err)
		}
		backoff *= 2
	}
}

// refusedByHop reports whether err is the answer of a hop that cannot open the connection to the target, such as an
// SSH server's "connect failed" for an IPv6 target it has no route to: the way to the hop works, and dialing again
// only asks it again, and keeps the client waiting for a failure, rather than trying another address of the target.
// An SSH server short of resources may answer otherwise later, and is asked again.
func refusedByHop(err error) bool {
	var open *ssh.OpenChannelError
	return errors.As(err, &open) && open.Reason != ssh.ResourceShortage
}

// final reports whether err is an answer that dialing again within moments would only get again, while keeping the
// client waiting for it, rather than trying another address of the target or failing over to it: the connection was
// refused, or the host or network cannot be reached, as a socket or an ICMP error tells, see netflow.ICMPErrorOf; the
// name of the target does not exist; or the dial timed out, which took long enough for one try.
func final(err error) bool {
	if _, ok := netflow.ICMPErrorOf(err); ok {
		return true
	}
	if dnsErr, ok := errors.AsType[*net.DNSError](err); ok && dnsErr.IsNotFound {
		return true
	}
	netErr, ok := errors.AsType[net.Error](err)
	return ok && netErr.Timeout()
}

// unsupported reports whether err says the way cannot do what was asked at all, which no retry changes.
func unsupported(err error) bool {
	return errors.Is(err, errors.ErrUnsupported) || errors.Is(err, permuteproxy.ErrUnsupported)
}

// joinContextErr appends ctxErr unless the last dial error already wraps it.
func joinContextErr(errs []error, ctxErr error) error {
	if !errors.Is(errs[len(errs)-1], ctxErr) {
		errs = append(errs, ctxErr)
	}
	return errors.Join(errs...)
}
