package auth

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"golang.org/x/crypto/bcrypt"
)

var (
	ErrInvalidCallsign = errors.New("callsign must be 2-24 chars (letters, digits, _, -)")
	ErrInvalidPassword = errors.New("password must be at least 6 characters")
	ErrLongPassword    = errors.New("password is too long: use up to 72 characters")
	ErrInvalidToken    = errors.New("invalid or expired session token")
	callsignRe         = regexp.MustCompile(`^[A-Za-z0-9_-]{2,24}$`)
)

// Placeholders published in this repository: anyone could forge tokens signed with them.
var publishedSecrets = []string{"change-me-in-production-32-chars", "replace-with-random-32-plus-byte-secret"}

// ValidateSecret rejects token-signing secrets that are missing, short or publicly known.
func ValidateSecret(secret string) error {
	secret = strings.TrimSpace(secret)
	const hint = "set it to a private random value, e.g. from: openssl rand -hex 32"
	switch {
	case secret == "":
		return errors.New("AUTH_SECRET is not set: " + hint)
	case slices.Contains(publishedSecrets, secret):
		return errors.New("AUTH_SECRET is a published placeholder, so anyone could log in as any player: " + hint)
	case len(secret) < 16:
		return errors.New("AUTH_SECRET is shorter than 16 characters: " + hint)
	}
	return nil
}

type Service struct {
	secret []byte
}

func NewService(secret string) *Service {
	var key []byte
	if len(strings.TrimSpace(secret)) >= 16 {
		key = []byte(strings.TrimSpace(secret))
	} else {
		key = make([]byte, 32)
		_, _ = rand.Read(key)
	}
	return &Service{secret: key}
}

func SanitizeCallsign(raw string) (string, error) {
	cs := strings.TrimSpace(raw)
	if !callsignRe.MatchString(cs) {
		return "", ErrInvalidCallsign
	}
	return cs, nil
}

func HashPassword(pw string) (string, error) {
	if len(pw) < 6 {
		return "", ErrInvalidPassword
	}
	if len(pw) > 72 { // as much as bcrypt takes
		return "", ErrLongPassword
	}
	b, err := bcrypt.GenerateFromPassword([]byte(pw), bcrypt.DefaultCost)
	if err != nil {
		return "", err
	}
	return string(b), nil
}

func CheckPassword(hash, pw string) bool {
	if hash == "" {
		return false
	}
	return bcrypt.CompareHashAndPassword([]byte(hash), []byte(pw)) == nil
}

func HashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

func (s *Service) IssueToken(playerID, callsign string) string {
	payload := fmt.Sprintf("%s|%s|%d", playerID, callsign, time.Now().Unix())
	enc := base64.RawURLEncoding.EncodeToString([]byte(payload))
	mac := hmac.New(sha256.New, s.secret)
	mac.Write([]byte(enc))
	sig := base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
	return enc + "." + sig
}

func (s *Service) VerifyToken(token string) (playerID, callsign string, err error) {
	parts := strings.Split(token, ".")
	if len(parts) != 2 {
		return "", "", ErrInvalidToken
	}
	mac := hmac.New(sha256.New, s.secret)
	mac.Write([]byte(parts[0]))
	wantSig := base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
	if !hmac.Equal([]byte(parts[1]), []byte(wantSig)) {
		return "", "", ErrInvalidToken
	}
	raw, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil {
		return "", "", ErrInvalidToken
	}
	fields := strings.Split(string(raw), "|")
	if len(fields) != 3 {
		return "", "", ErrInvalidToken
	}
	return fields[0], fields[1], nil
}

// TokenBucket provides lightweight per-client rate limiting.
type TokenBucket struct {
	mu      sync.Mutex
	buckets map[string]*bucketState
	rate    float64
	burst   float64
	swept   time.Time
}

type bucketState struct {
	tokens float64
	last   time.Time
}

func NewTokenBucket(ratePerSec, burst float64) *TokenBucket {
	return &TokenBucket{
		buckets: make(map[string]*bucketState),
		rate:    ratePerSec,
		burst:   burst,
	}
}

func (tb *TokenBucket) Allow(key string) bool {
	now := time.Now()
	tb.mu.Lock()
	defer tb.mu.Unlock()
	if full := time.Duration(tb.burst / tb.rate * float64(time.Second)); now.Sub(tb.swept) > max(full, time.Minute) {
		tb.swept = now
		for k, b := range tb.buckets {
			if now.Sub(b.last) >= full { // the same as one never used
				delete(tb.buckets, k)
			}
		}
	}
	b, ok := tb.buckets[key]
	if !ok {
		tb.buckets[key] = &bucketState{tokens: tb.burst - 1, last: now}
		return true
	}
	elapsed := now.Sub(b.last).Seconds()
	b.last = now
	b.tokens += elapsed * tb.rate
	if b.tokens > tb.burst {
		b.tokens = tb.burst
	}
	if b.tokens < 1 {
		return false
	}
	b.tokens -= 1
	return true
}
