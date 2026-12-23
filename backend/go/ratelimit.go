package main

import (
	"container/list"
	"net/http"
	"net/netip"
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
	mu     sync.Mutex
	byKey  map[authClient]*list.Element
	recent list.List
	now    func() time.Time
}

func newAuthLimiter() *authLimiter {
	return &authLimiter{byKey: make(map[authClient]*list.Element), now: time.Now}
}

func (l *authLimiter) accepts(r *http.Request) bool {
	if r.Method != http.MethodPost || (r.URL.Path != "/api/auth/login" && r.URL.Path != "/api/auth/register") {
		return true
	}
	ipPort, err := netip.ParseAddrPort(r.RemoteAddr)
	ip := ipPort.Addr()
	if err != nil {
		ip, _ = netip.ParseAddr(r.RemoteAddr)
	}
	client := authClient{ip: ip.Unmap(), route: r.URL.Path}

	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	if elem, ok := l.byKey[client]; ok {
		l.recent.MoveToFront(elem)
		attempts := elem.Value.(*authAttempts)
		if !now.Before(attempts.windowEnd) {
			attempts.windowEnd, attempts.count = now.Add(authWindow), 1
			return true
		}
		if attempts.count == authMaxAttempts {
			return false
		}
		attempts.count++
		return true
	}

	// Match the Java limiter's least-recently-used eviction, including rejected requests.
	attempts := authAttempts{client: client, windowEnd: now.Add(authWindow), count: 1}
	if len(l.byKey) == authMaxKeys {
		elem := l.recent.Back()
		old := elem.Value.(*authAttempts)
		delete(l.byKey, old.client)
		*old = attempts
		l.recent.MoveToFront(elem)
		l.byKey[client] = elem
	} else {
		entry := new(authAttempts)
		*entry = attempts
		l.byKey[client] = l.recent.PushFront(entry)
	}
	return true
}
