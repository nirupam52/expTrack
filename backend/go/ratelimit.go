package main

import (
	"container/list"
	"fmt"
	"net/http"
	"net/netip"
	"strings"
	"sync"
	"time"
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
	client    authClient
	windowEnd time.Time
	count     int
}

type authLimiter struct {
	mu             sync.Mutex
	clients        map[authClient]*list.Element
	recent         list.List // Most recently used client first.
	now            func() time.Time
	trustedProxies []netip.Prefix
}

func newAuthLimiter(trustedProxies []netip.Prefix) *authLimiter {
	return &authLimiter{
		clients:        make(map[authClient]*list.Element),
		now:            time.Now,
		trustedProxies: trustedProxies,
	}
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
	entry := l.clients[client]
	if entry == nil {
		if len(l.clients) == authMaxKeys {
			entry = l.recent.Back()
			delete(l.clients, entry.Value.(*authAttempts).client)
		} else {
			entry = l.recent.PushFront(new(authAttempts))
		}
		*entry.Value.(*authAttempts) = authAttempts{client: client, windowEnd: now.Add(authWindow)}
		l.clients[client] = entry
	}
	l.recent.MoveToFront(entry)
	attempts := entry.Value.(*authAttempts)
	if !now.Before(attempts.windowEnd) {
		attempts.windowEnd = now.Add(authWindow)
		attempts.count = 0
	}
	if attempts.count == authMaxAttempts {
		return false
	}
	attempts.count++
	return true
}
