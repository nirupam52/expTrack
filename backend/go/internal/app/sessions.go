package app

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
	sessionAccountHeader = "X-ExpTrack-Account"
	sessionCookieName    = "EXPTRACK_SESSION"
	sessionIdleTime      = 30 * time.Minute
	maxAnonymous         = 10_000
	sessionSecretSize    = 32
	sessionSecretLen     = (sessionSecretSize*8 + 5) / 6 // base64url without padding
)

type browserSession struct {
	id        string
	token     string
	userID    int64
	email     string
	expiresAt time.Time
	node      *list.Element
}

type sessionProof struct {
	id        string
	csrfToken string
}

// The zero value leaves the browser's cookie unchanged.
type sessionCookie struct {
	id    string
	clear bool
}

type sessions struct {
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
	if r.Header.Get(sessionAccountHeader) != "" {
		s.mu.Unlock()
		return ""
	}
	id, token := s.create(0, "", now)
	s.mu.Unlock()
	s.writeCookie(w, sessionCookie{id: id})
	return token
}

func (s *sessions) acceptsCSRF(r *http.Request) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.now()
	session := s.withCSRF(requestSessionProof(r), now)
	if session == nil {
		return false
	}
	s.touch(session, now)
	return true
}

func (s *sessions) rotate(proof sessionProof, userID int64, email string) (sessionCookie, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.now()
	previous := s.withCSRF(proof, now)
	if previous == nil {
		return sessionCookie{}, false
	}
	// Revalidate and replace under the same lock so only one request can rotate this ID.
	s.remove(previous)
	id, _ := s.create(userID, email, now)
	return sessionCookie{id: id}, true
}

// The browser can assert which account its view belongs to. The cookie still
// determines authorization; an assertion can only reject a request.
func (s *sessions) matchesAccount(r *http.Request, email string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	session := s.active(sessionID(r), s.now())
	return session != nil && session.userID != 0 && session.email == email
}

func (s *sessions) userID(id string) int64 {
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

func (s *sessions) signOut(id string) sessionCookie {
	if id != "" {
		s.mu.Lock()
		if session := s.byID[id]; session != nil {
			s.remove(session)
		}
		s.mu.Unlock()
	}
	return sessionCookie{clear: true}
}

func (s *sessions) revokeAccount(userID int64) sessionCookie {
	s.mu.Lock()
	defer s.mu.Unlock()
	for session := range s.byUser[userID] {
		s.remove(session)
	}
	return sessionCookie{clear: true}
}

// Session index and expiry lists are always accessed under s.mu.
func (s *sessions) withCSRF(proof sessionProof, now time.Time) *browserSession {
	session := s.active(proof.id, now)
	if session != nil && subtle.ConstantTimeCompare([]byte(session.token), []byte(proof.csrfToken)) == 1 {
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

func (s *sessions) create(userID int64, email string, now time.Time) (string, string) {
	s.prune(&s.anonymous, now)
	s.prune(&s.signedIn, now)
	if userID == 0 && s.anonymous.Len() == maxAnonymous {
		s.remove(s.anonymous.Front().Value.(*browserSession))
	}

	for {
		id := newSessionSecret()
		if _, exists := s.byID[id]; !exists {
			session := &browserSession{
				id: id, token: newSessionSecret(), userID: userID, email: email, expiresAt: now.Add(sessionIdleTime),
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

func (s *sessions) writeCookie(w http.ResponseWriter, cookie sessionCookie) {
	if cookie == (sessionCookie{}) {
		return
	}
	maxAge := 0
	if cookie.clear {
		maxAge = -1
	}
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookieName,
		Value:    cookie.id,
		Path:     "/",
		MaxAge:   maxAge,
		Secure:   s.secure,
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
	})
}

func requestSessionProof(r *http.Request) sessionProof {
	return sessionProof{id: sessionID(r), csrfToken: r.Header.Get("X-CSRF-TOKEN")}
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
