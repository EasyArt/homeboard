package main

import (
	"crypto/hmac"
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

const cookieName = "hb_session"
const sessionTTL = 14 * 24 * time.Hour

type failRec struct {
	n     int
	until time.Time
}

type Auth struct {
	store      *Store
	trustProxy bool
	mu         sync.Mutex
	fails      map[string]*failRec
}

func NewAuth(s *Store, trustProxy bool) *Auth {
	return &Auth{store: s, trustProxy: trustProxy, fails: map[string]*failRec{}}
}

func hashPassword(pw string, salt []byte) string {
	k, err := pbkdf2.Key(sha256.New, pw, salt, 210000, 32)
	if err != nil {
		return ""
	}
	return hex.EncodeToString(k)
}

func newUser(name, pw string) User {
	salt := make([]byte, 16)
	_, _ = rand.Read(salt)
	return User{ID: newID(), Username: name, Salt: hex.EncodeToString(salt), Hash: hashPassword(pw, salt)}
}

func (u User) check(pw string) bool {
	salt, err := hex.DecodeString(u.Salt)
	if err != nil {
		return false
	}
	h := hashPassword(pw, salt)
	return subtle.ConstantTimeCompare([]byte(h), []byte(u.Hash)) == 1
}

func (a *Auth) key() []byte {
	k, _ := base64.StdEncoding.DecodeString(a.store.Get().Secret)
	return k
}

func (a *Auth) token(u User) string {
	payload := u.ID + "|" + strconv.FormatInt(time.Now().Add(sessionTTL).Unix(), 10) + "|" + u.Hash[:8]
	m := hmac.New(sha256.New, a.key())
	m.Write([]byte(payload))
	return base64.RawURLEncoding.EncodeToString([]byte(payload)) + "." + hex.EncodeToString(m.Sum(nil))
}

func (a *Auth) UserFrom(r *http.Request) *User {
	c, err := r.Cookie(cookieName)
	if err != nil {
		return nil
	}
	parts := strings.SplitN(c.Value, ".", 2)
	if len(parts) != 2 {
		return nil
	}
	raw, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil {
		return nil
	}
	m := hmac.New(sha256.New, a.key())
	m.Write(raw)
	if !hmac.Equal([]byte(hex.EncodeToString(m.Sum(nil))), []byte(parts[1])) {
		return nil
	}
	f := strings.Split(string(raw), "|")
	if len(f) != 3 {
		return nil
	}
	exp, err := strconv.ParseInt(f[1], 10, 64)
	if err != nil || time.Now().Unix() > exp {
		return nil
	}
	for _, u := range a.store.Get().Users {
		if u.ID == f[0] && u.Hash[:8] == f[2] {
			uu := u
			return &uu
		}
	}
	return nil
}

func isHTTPS(r *http.Request) bool {
	return r.TLS != nil || strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https")
}

func (a *Auth) SetCookie(w http.ResponseWriter, r *http.Request, u User) {
	http.SetCookie(w, &http.Cookie{Name: cookieName, Value: a.token(u), Path: "/", HttpOnly: true,
		SameSite: http.SameSiteLaxMode, Secure: isHTTPS(r), MaxAge: int(sessionTTL.Seconds())})
}

func (a *Auth) ClearCookie(w http.ResponseWriter, r *http.Request) {
	http.SetCookie(w, &http.Cookie{Name: cookieName, Value: "", Path: "/", HttpOnly: true,
		SameSite: http.SameSiteLaxMode, Secure: isHTTPS(r), MaxAge: -1})
}

func (a *Auth) clientIP(r *http.Request) string {
	if a.trustProxy {
		if x := r.Header.Get("X-Forwarded-For"); x != "" {
			return strings.TrimSpace(strings.Split(x, ",")[0])
		}
	}
	h, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return h
}

// Blocked: nach 5 Fehlversuchen 1 Minute Sperre pro IP.
func (a *Auth) Blocked(ip string) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	f := a.fails[ip]
	return f != nil && time.Now().Before(f.until)
}

func (a *Auth) Fail(ip string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	f := a.fails[ip]
	if f == nil {
		f = &failRec{}
		a.fails[ip] = f
	}
	f.n++
	if f.n >= 5 {
		f.n = 0
		f.until = time.Now().Add(time.Minute)
	}
}

func (a *Auth) Success(ip string) {
	a.mu.Lock()
	delete(a.fails, ip)
	a.mu.Unlock()
}
