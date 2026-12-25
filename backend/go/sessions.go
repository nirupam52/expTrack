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
	node      *list.Element
}

type sessions struct {
	// Serialize credential rechecks and session issuance with password updates
	// and revocation, without holding mu across database or Argon2 work.
	credentials [64]sync.Mutex

	mu        sync.Mutex
	byID      map[string]*browserSession
	byUser    map[int64]map[*browserSession]struct{}
	anonymous list.List
	signedIn  list.List
	secure    bool
	now       func() time.Time
}

func newSessions(secure bool) *sessions {
	return &sessions{
		byID: make(map[string]*browserSession), byUser: make(map[int64]map[*browserSession]struct{}),
		secure: secure, now: time.Now,
	}
}

func (s *sessions) csrf(w http.ResponseWriter, r *http.Request) string {
	id := sessionID(r)
	s.mu.Lock()
	now := s.now()
	if session := s.active(id, now); session != nil {
		s.touch(session, now)
		s.mu.Unlock()
		return session.token
	}
	id, token := s.create(0, now)
	s.mu.Unlock()
	s.setCookie(w, id, 0)
	return token
}

func (s *sessions) acceptsCSRF(r *http.Request) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.now()
	session := s.withCSRF(r, now)
	if session == nil {
		return false
	}
	s.touch(session, now)
	return true
}

func (s *sessions) signIn(w http.ResponseWriter, r *http.Request, userID int64) bool {
	s.mu.Lock()
	now := s.now()
	previous := s.withCSRF(r, now)
	if previous == nil {
		s.mu.Unlock()
		return false
	}
	// Revalidate and replace under the same lock so only one request can rotate this ID.
	s.remove(previous)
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
	session := s.active(id, now)
	if session == nil || session.userID == 0 {
		return 0
	}
	s.touch(session, now)
	return session.userID
}

func (s *sessions) signOut(w http.ResponseWriter, r *http.Request) {
	if id := sessionID(r); id != "" {
		s.mu.Lock()
		if session := s.byID[id]; session != nil {
			s.remove(session)
		}
		s.mu.Unlock()
	}
	s.setCookie(w, "", -1)
}

func (s *sessions) credentialLock(userID int64) *sync.Mutex {
	return &s.credentials[uint64(userID)%uint64(len(s.credentials))]
}

func (s *sessions) revokeAccount(userID int64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for session := range s.byUser[userID] {
		s.remove(session)
	}
}

// Session index and expiry lists are always accessed under s.mu.
func (s *sessions) withCSRF(r *http.Request, now time.Time) *browserSession {
	session := s.active(sessionID(r), now)
	if session != nil && subtle.ConstantTimeCompare([]byte(session.token), []byte(r.Header.Get("X-CSRF-TOKEN"))) == 1 {
		return session
	}
	return nil
}

func (s *sessions) active(id string, now time.Time) *browserSession {
	session := s.byID[id]
	if session != nil && !now.Before(session.expiresAt) {
		s.remove(session)
		return nil
	}
	return session
}

func (s *sessions) create(userID int64, now time.Time) (string, string) {
	s.prune(&s.anonymous, now)
	s.prune(&s.signedIn, now)
	if userID == 0 && s.anonymous.Len() == maxAnonymous {
		s.remove(s.anonymous.Front().Value.(*browserSession))
	}

	for {
		id := newSessionSecret()
		if _, exists := s.byID[id]; !exists {
			session := &browserSession{
				id: id, token: newSessionSecret(), userID: userID, expiresAt: now.Add(sessionIdleTime),
			}
			session.node = s.expiryList(userID).PushBack(session)
			s.byID[id] = session
			if userID != 0 {
				browserSessions := s.byUser[userID]
				if browserSessions == nil {
					browserSessions = make(map[*browserSession]struct{})
					s.byUser[userID] = browserSessions
				}
				browserSessions[session] = struct{}{}
			}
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

func (s *sessions) touch(session *browserSession, now time.Time) {
	session.expiresAt = now.Add(sessionIdleTime)
	s.expiryList(session.userID).MoveToBack(session.node)
}

func (s *sessions) remove(session *browserSession) {
	delete(s.byID, session.id)
	if session.userID != 0 {
		browserSessions := s.byUser[session.userID]
		delete(browserSessions, session)
		if len(browserSessions) == 0 {
			delete(s.byUser, session.userID)
		}
	}
	s.expiryList(session.userID).Remove(session.node)
}

func (s *sessions) prune(expiry *list.List, now time.Time) {
	for element := expiry.Front(); element != nil; element = expiry.Front() {
		session := element.Value.(*browserSession)
		if now.Before(session.expiresAt) {
			return
		}
		s.remove(session)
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
