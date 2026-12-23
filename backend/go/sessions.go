package main

import (
	"container/list"
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"net/http"
	"sync"
	"time"
)

const (
	sessionCookieName = "EXPTRACK_SESSION"
	sessionIdleTime   = 30 * time.Minute
	maxAnonymous      = 10_000
	sessionSecretSize = 32
	sessionSecretLen  = (sessionSecretSize*8 + 5) / 6 // base64url without padding
)

type browserSession struct {
	id        string
	token     string
	userID    int64
	expiresAt time.Time
}

type sessions struct {
	mu        sync.Mutex
	byID      map[string]*list.Element
	anonymous list.List
	signedIn  list.List
	secure    bool
	now       func() time.Time
}

func newSessions(secure bool) *sessions {
	return &sessions{byID: make(map[string]*list.Element), secure: secure, now: time.Now}
}

func (s *sessions) csrf(w http.ResponseWriter, r *http.Request) string {
	id := sessionID(r)
	s.mu.Lock()
	now := s.now()
	if element, session := s.active(id, now); session != nil {
		s.touch(element, session, now)
		s.mu.Unlock()
		return session.token
	}
	id, token := s.create(0, now)
	s.mu.Unlock()
	s.setCookie(w, id, 0)
	return token
}

func (s *sessions) acceptsCSRF(r *http.Request) bool {
	id, token := sessionID(r), r.Header.Get("X-CSRF-TOKEN")
	if id == "" || len(token) != sessionSecretLen {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.now()
	element, session := s.active(id, now)
	if session == nil || !session.matches(token) {
		return false
	}
	s.touch(element, session, now)
	return true
}

func (s *sessions) signIn(w http.ResponseWriter, r *http.Request, userID int64) bool {
	previousID, token := sessionID(r), r.Header.Get("X-CSRF-TOKEN")
	if previousID == "" || len(token) != sessionSecretLen {
		return false
	}
	s.mu.Lock()
	now := s.now()
	element, previous := s.active(previousID, now)
	if previous == nil || !previous.matches(token) {
		s.mu.Unlock()
		return false
	}
	// Revalidate and replace under the same lock so only one request can rotate this ID.
	s.remove(element, previous)
	id, _ := s.create(userID, now)
	s.mu.Unlock()
	s.setCookie(w, id, 0)
	return true
}

func (s *sessions) userID(r *http.Request) int64 {
	id := sessionID(r)
	if id == "" {
		return 0
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.now()
	element, session := s.active(id, now)
	if session == nil || session.userID == 0 {
		return 0
	}
	s.touch(element, session, now)
	return session.userID
}

func (s *sessions) signOut(w http.ResponseWriter, r *http.Request) {
	if id := sessionID(r); id != "" {
		s.mu.Lock()
		if element := s.byID[id]; element != nil {
			s.remove(element, element.Value.(*browserSession))
		}
		s.mu.Unlock()
	}
	s.setCookie(w, "", -1)
}

// Session index and expiry lists are always accessed under s.mu.
func (s *sessions) active(id string, now time.Time) (*list.Element, *browserSession) {
	element := s.byID[id]
	if element == nil {
		return nil, nil
	}
	session := element.Value.(*browserSession)
	if !now.Before(session.expiresAt) {
		s.remove(element, session)
		return nil, nil
	}
	return element, session
}

func (s *sessions) create(userID int64, now time.Time) (string, string) {
	s.prune(&s.anonymous, now)
	s.prune(&s.signedIn, now)
	if userID == 0 && s.anonymous.Len() == maxAnonymous {
		oldest := s.anonymous.Front()
		s.remove(oldest, oldest.Value.(*browserSession))
	}

	for {
		id := newSessionSecret()
		if _, exists := s.byID[id]; !exists {
			session := &browserSession{
				id: id, token: newSessionSecret(), userID: userID, expiresAt: now.Add(sessionIdleTime),
			}
			s.byID[id] = s.expiryList(userID).PushBack(session)
			return id, session.token
		}
	}
}

func (s *sessions) expiryList(userID int64) *list.List {
	if userID == 0 {
		return &s.anonymous
	}
	return &s.signedIn
}

func (s *sessions) touch(element *list.Element, session *browserSession, now time.Time) {
	session.expiresAt = now.Add(sessionIdleTime)
	s.expiryList(session.userID).MoveToBack(element)
}

func (s *sessions) remove(element *list.Element, session *browserSession) {
	delete(s.byID, session.id)
	s.expiryList(session.userID).Remove(element)
}

func (s *sessions) prune(expiry *list.List, now time.Time) {
	for element := expiry.Front(); element != nil; element = expiry.Front() {
		session := element.Value.(*browserSession)
		if now.Before(session.expiresAt) {
			return
		}
		s.remove(element, session)
	}
}

func (s *sessions) setCookie(w http.ResponseWriter, id string, maxAge int) {
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookieName,
		Value:    id,
		Path:     "/",
		MaxAge:   maxAge,
		Secure:   s.secure,
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
	})
}

func (s browserSession) matches(token string) bool {
	return subtle.ConstantTimeCompare([]byte(s.token), []byte(token)) == 1
}

func sessionID(r *http.Request) string {
	cookie, err := r.Cookie(sessionCookieName)
	if err != nil || len(cookie.Value) != sessionSecretLen {
		return ""
	}
	return cookie.Value
}

func newSessionSecret() string {
	var secret [sessionSecretSize]byte
	var encoded [sessionSecretLen]byte
	rand.Read(secret[:]) // crypto/rand terminates the process if the system RNG fails.
	base64.RawURLEncoding.Encode(encoded[:], secret[:])
	return string(encoded[:])
}
