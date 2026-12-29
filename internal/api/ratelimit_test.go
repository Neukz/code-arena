package api

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

// fakeClock is a manually advanced clock for the rate limiter.
type fakeClock struct{ now time.Time }

func (c *fakeClock) Now() time.Time          { return c.now }
func (c *fakeClock) Advance(d time.Duration) { c.now = c.now.Add(d) }

func newTestLimiter(perMinute, burst int) (*rateLimiter, *fakeClock) {
	clock := &fakeClock{now: time.Date(2026, 12, 29, 12, 0, 0, 0, time.UTC)}
	l := newRateLimiter(perMinute, burst)
	l.now = clock.Now
	return l, clock
}

func TestRateLimiter_AllowsBurstThenRejectsWithRetryAfter(t *testing.T) {
	l, _ := newTestLimiter(60, 2)

	for i := range 2 {
		if ok, _ := l.allow("10.0.0.1"); !ok {
			t.Fatalf("request %d within the burst was rejected", i+1)
		}
	}
	ok, retryAfter := l.allow("10.0.0.1")
	if ok {
		t.Fatal("request beyond the burst was allowed")
	}
	// 60 per minute refills one token per second.
	if retryAfter != time.Second {
		t.Errorf("retryAfter = %v, want 1s", retryAfter)
	}
}

func TestRateLimiter_RejectedRequestsDoNotUseTokens(t *testing.T) {
	l, clock := newTestLimiter(60, 1)

	l.allow("10.0.0.1")
	for range 5 {
		l.allow("10.0.0.1")
	}
	clock.Advance(time.Second)
	if ok, _ := l.allow("10.0.0.1"); !ok {
		t.Error("request after one refill interval was rejected; rejected requests must not reserve tokens")
	}
}

func TestRateLimiter_RefillsOverTime(t *testing.T) {
	l, clock := newTestLimiter(10, 1)

	l.allow("10.0.0.1")
	clock.Advance(5 * time.Second)
	if ok, retryAfter := l.allow("10.0.0.1"); ok || retryAfter != time.Second {
		t.Errorf("after 5s at 10 per minute: ok = %v, retryAfter = %v; want rejected, 1s", ok, retryAfter)
	}
	clock.Advance(time.Second)
	if ok, _ := l.allow("10.0.0.1"); !ok {
		t.Error("request after the 6s refill interval was rejected")
	}
}

func TestRateLimiter_ClientsAreIndependent(t *testing.T) {
	l, _ := newTestLimiter(60, 1)

	l.allow("10.0.0.1")
	if ok, _ := l.allow("10.0.0.2"); !ok {
		t.Error("a second client was limited by the first client's requests")
	}
}

func TestRateLimiter_EvictsIdleClients(t *testing.T) {
	l, clock := newTestLimiter(60, 1)

	l.allow("10.0.0.1")
	clock.Advance(l.idleTTL + time.Second)
	l.allow("10.0.0.2")

	l.mu.Lock()
	defer l.mu.Unlock()
	if _, ok := l.clients["10.0.0.1"]; ok {
		t.Error("idle client was not evicted")
	}
	if _, ok := l.clients["10.0.0.2"]; !ok {
		t.Error("active client was evicted")
	}
}

func TestRateLimiter_CapsClientsDroppingTheLeastRecentlyUsed(t *testing.T) {
	l, _ := newTestLimiter(60, 1)
	l.maxClients = 2

	l.allow("10.0.0.1")
	l.allow("10.0.0.2")
	l.allow("10.0.0.1") // 10.0.0.2 is now the least recently used
	l.allow("10.0.0.3")

	l.mu.Lock()
	defer l.mu.Unlock()
	if len(l.clients) != 2 {
		t.Fatalf("tracking %d clients, want the cap of 2", len(l.clients))
	}
	if _, ok := l.clients["10.0.0.2"]; ok {
		t.Error("the least recently used client was kept")
	}
	for _, ip := range []string{"10.0.0.1", "10.0.0.3"} {
		if _, ok := l.clients[ip]; !ok {
			t.Errorf("recently used client %s was dropped", ip)
		}
	}
}

func TestClientKey(t *testing.T) {
	for _, tc := range []struct{ remoteAddr, want string }{
		{"192.0.2.1:1000", "192.0.2.1"},
		{"[::ffff:192.0.2.1]:1000", "192.0.2.1"},
		// Every address in one /64 local network shares a bucket; another /64 gets its own.
		{"[2001:db8:1:2::1]:1000", "2001:db8:1:2::/64"},
		{"[2001:db8:1:2:ffff:ffff:ffff:ffff]:2000", "2001:db8:1:2::/64"},
		{"[2001:db8:1:3::1]:1000", "2001:db8:1:3::/64"},
		{"not-an-address", "not-an-address"},
	} {
		r := httptest.NewRequest(http.MethodPost, "/", nil)
		r.RemoteAddr = tc.remoteAddr
		if got := clientKey(r); got != tc.want {
			t.Errorf("clientKey(%q) = %q, want %q", tc.remoteAddr, got, tc.want)
		}
	}
}

func TestRateLimiter_IdleTTLOutlastsAFullRefill(t *testing.T) {
	// Evicting a client is only lossless once its bucket would be full again.
	l, _ := newTestLimiter(1, 100)
	if refill := time.Duration(100) * time.Minute; l.idleTTL < refill {
		t.Errorf("idleTTL = %v, shorter than the %v a full refill takes", l.idleTTL, refill)
	}
}
