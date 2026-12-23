package main

import (
	"net/http"
	"net/netip"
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
	mu    sync.Mutex
	cache *simplelru.LRU[authClient, authAttempts]
	now   func() time.Time
}

func newAuthLimiter() *authLimiter {
	cache, _ := simplelru.NewLRU[authClient, authAttempts](authMaxKeys, nil)
	return &authLimiter{cache: cache, now: time.Now}
}

func (l *authLimiter) accepts(r *http.Request) bool {
	ipPort, err := netip.ParseAddrPort(r.RemoteAddr)
	ip := ipPort.Addr()
	if err != nil {
		ip, _ = netip.ParseAddr(r.RemoteAddr)
	}
	client := authClient{ip: ip.Unmap(), route: r.URL.Path}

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
