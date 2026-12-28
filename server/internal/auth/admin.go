package auth

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"strconv"
	"strings"
	"time"
)

const adminTokenLife = time.Minute

// IssueAdminToken proves knowledge of the server secret for a minute. Its signed text
// contains "|", which player tokens never sign, so neither can stand in for the other.
func (s *Service) IssueAdminToken(now time.Time) string {
	ts := strconv.FormatInt(now.Unix(), 10)
	mac := hmac.New(sha256.New, s.secret)
	mac.Write([]byte("voidwright-admin|" + ts))
	return "admin." + ts + "." + base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}

func (s *Service) VerifyAdminToken(token string, now time.Time) error {
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return ErrInvalidToken
	}
	ts, err := strconv.ParseInt(parts[1], 10, 64)
	if err != nil {
		return ErrInvalidToken
	}
	issued := time.Unix(ts, 0)
	if !hmac.Equal([]byte(token), []byte(s.IssueAdminToken(issued))) || now.Sub(issued).Abs() > adminTokenLife {
		return ErrInvalidToken
	}
	return nil
}
