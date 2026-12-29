package api

import (
	"container/list"
	"fmt"
	"math"
	"net"
	"net/http"
	"net/netip"
	"strconv"
	"sync"
	"time"

	"golang.org/x/time/rate"
)

const (
	// minIdleTTL is how long a client's bucket is kept after its last request.
	minIdleTTL = 10 * time.Minute
	// maxClients caps the buckets held at once, so memory stays bounded however
	// many addresses send requests. Past it, the least recently used is dropped.
	maxClients = 100_000
)

// rateLimiter is a token bucket per client (see clientKey). It lives in one API
// instance, so with several replicas each one limits on its own.
type rateLimiter struct {
	mu         sync.Mutex
	clients    map[string]*list.Element // values are *clientBucket
	recent     *list.List               // most recently used at the front
	limit      rate.Limit
	burst      int
	idleTTL    time.Duration
	maxClients int
	now        func() time.Time
}

type clientBucket struct {
	key      string
	limiter  *rate.Limiter
	lastSeen time.Time
}

func newRateLimiter(perMinute, burst int) *rateLimiter {
	limit := rate.Limit(float64(perMinute) / 60)
	// An idle bucket is dropped only once it would have refilled completely, so
	// forgetting it never gives the client more requests than it would have had.
	// Only buckets dropped at the maxClients cap can lose that.
	fullRefill := time.Duration(float64(burst) / float64(limit) * float64(time.Second))
	return &rateLimiter{
		clients:    make(map[string]*list.Element),
		recent:     list.New(),
		limit:      limit,
		burst:      burst,
		idleTTL:    max(minIdleTTL, fullRefill),
		maxClients: maxClients,
		now:        time.Now,
	}
}

// allow reports whether the client may make a request now and, if not, how long
// until it may. A rejected request uses no token.
func (l *rateLimiter) allow(client string) (bool, time.Duration) {
	now := l.now()
	l.mu.Lock()
	defer l.mu.Unlock()

	// The least recently used buckets are at the back, so idle ones are found there.
	for e := l.recent.Back(); e != nil && now.Sub(e.Value.(*clientBucket).lastSeen) > l.idleTTL; e = l.recent.Back() {
		l.remove(e)
	}

	e, ok := l.clients[client]
	if ok {
		l.recent.MoveToFront(e)
	} else {
		if l.recent.Len() >= l.maxClients {
			l.remove(l.recent.Back())
		}
		e = l.recent.PushFront(&clientBucket{key: client, limiter: rate.NewLimiter(l.limit, l.burst)})
		l.clients[client] = e
	}
	b := e.Value.(*clientBucket)
	b.lastSeen = now

	r := b.limiter.ReserveN(now, 1)
	if delay := r.DelayFrom(now); delay > 0 {
		r.CancelAt(now)
		return false, delay
	}
	return true, 0
}

func (l *rateLimiter) remove(e *list.Element) {
	l.recent.Remove(e)
	delete(l.clients, e.Value.(*clientBucket).key)
}

// limitSubmissions rejects a client's submissions beyond the configured rate with
// 429 and a Retry-After header. Without a configured limit it returns next.
func (h *Handler) limitSubmissions(next http.Handler) http.Handler {
	if h.submissionLimiter == nil {
		return next
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ok, delay := h.submissionLimiter.allow(clientKey(r))
		if ok {
			next.ServeHTTP(w, r)
			return
		}
		// Round away floating-point noise before rounding up to whole seconds.
		seconds := int(math.Ceil(delay.Round(time.Millisecond).Seconds()))
		unit := "seconds"
		if seconds == 1 {
			unit = "second"
		}
		w.Header().Set("Retry-After", strconv.Itoa(seconds))
		h.writeError(w, http.StatusTooManyRequests, "rate_limited",
			fmt.Sprintf("too many submissions; try again in %d %s", seconds, unit))
	})
}

// clientKey identifies the client by the connection's peer address. Forwarded
// headers are not trusted: behind a reverse proxy, every client shares the
// proxy's address. An IPv6 local network is a /64, and its devices rotate their
// addresses within it, so an IPv6 client is keyed by its /64, much like an IPv4
// address shared behind NAT; keyed by full address, it could pick a new bucket
// at will.
func clientKey(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	addr, err := netip.ParseAddr(host)
	if err != nil {
		return host
	}
	addr = addr.Unmap()
	if addr.Is6() {
		return netip.PrefixFrom(addr, 64).Masked().String()
	}
	return addr.String()
}
