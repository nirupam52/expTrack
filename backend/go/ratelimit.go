package main

import (
	"fmt"
	"net/http"
	"net/netip"
	"strings"
	"sync"
	"time"

	"github.com/hashicorp/golang-lru/v2/simplelru"
)

const (
	authMaxAttempts = 10
	authWindow      = 60 * time.Second
	authMaxKeys     = 10_000
)

type authClient struct {
	ip    netip.Addr
	route string
}

type authAttempts struct {
	windowEnd time.Time
	count     int
}

type authLimiter struct {
	mu             sync.Mutex
	cache          *simplelru.LRU[authClient, authAttempts]
	now            func() time.Time
	trustedProxies []netip.Prefix
}

func newAuthLimiter(trustedProxies []netip.Prefix) *authLimiter {
	cache, _ := simplelru.NewLRU[authClient, authAttempts](authMaxKeys, nil)
	return &authLimiter{cache: cache, now: time.Now, trustedProxies: trustedProxies}
}

func parseTrustedProxies(value string) ([]netip.Prefix, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return nil, nil
	}
	var prefixes []netip.Prefix
	for raw := range strings.SplitSeq(value, ",") {
		prefix, err := netip.ParsePrefix(strings.TrimSpace(raw))
		if err != nil || prefix.Bits() == 0 || prefix.Addr().Is4In6() {
			return nil, fmt.Errorf("invalid CIDR %q in EXPTRACK_TRUSTED_PROXY_CIDRS", raw)
		}
		prefixes = append(prefixes, prefix.Masked())
	}
	return prefixes, nil
}

func (l *authLimiter) clientIP(r *http.Request) netip.Addr {
	ipPort, err := netip.ParseAddrPort(r.RemoteAddr)
	ip := ipPort.Addr()
	if err != nil {
		ip, _ = netip.ParseAddr(r.RemoteAddr)
	}
	ip = ip.WithZone("").Unmap()
	for _, prefix := range l.trustedProxies {
		if !prefix.Contains(ip) {
			continue
		}
		// The directly connected proxy must replace this header, not append to it.
		if values := r.Header.Values("X-Real-IP"); len(values) == 1 {
			client, err := netip.ParseAddr(values[0])
			if err == nil && client.Zone() == "" {
				return client.Unmap()
			}
		}
		break
	}
	return ip
}

func (l *authLimiter) accepts(r *http.Request) bool {
	client := authClient{ip: l.clientIP(r), route: r.URL.Path}

	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	attempts, ok := l.cache.Get(client)
	if !ok || !now.Before(attempts.windowEnd) {
		attempts = authAttempts{windowEnd: now.Add(authWindow)}
	}
	if attempts.count == authMaxAttempts {
		return false
	}
	attempts.count++
	l.cache.Add(client, attempts)
	return true
}
