package auth

import (
	"crypto/hmac"
	"crypto/rand"
	"encoding/base64"
	"strconv"
	"strings"
	"time"
)

// codeLetters leave out I, L, O and U, which are easily misread.
const codeLetters = "0123456789ABCDEFGHJKMNPQRSTVWXYZ"

// NewRecoveryCode makes a code that lets a player who lost their password choose another one, and
// what to keep of it. It has 80 random bits, so unlike a password it cannot be guessed from its hash.
func NewRecoveryCode() (code, hash string) {
	raw := make([]byte, 16)
	_, _ = rand.Read(raw)
	var b strings.Builder
	for i, r := range raw {
		if i > 0 && i%4 == 0 {
			b.WriteByte('-')
		}
		b.WriteByte(codeLetters[int(r)%len(codeLetters)])
	}
	return b.String(), hashCode(b.String())
}

// CheckRecoveryCode forgives small letters, missing dashes, and letters that look like numbers.
func CheckRecoveryCode(hash, typed string) bool {
	return hash != "" && hmac.Equal([]byte(hash), []byte(hashCode(typed)))
}

func hashCode(typed string) string {
	return HashToken(strings.NewReplacer("-", "", " ", "", "O", "0", "I", "1", "L", "1").Replace(strings.ToUpper(strings.TrimSpace(typed))))
}

const exportTicketLife = 5 * time.Minute

// IssueExportTicket lets whoever has it download one player's data, for a few minutes. It goes into an
// address that a browser opens, where a sign-in has no place. Its signed text contains "|", which
// those of sign-ins never do.
func (s *Service) IssueExportTicket(playerID string, now time.Time) string {
	text := base64.RawURLEncoding.EncodeToString([]byte(playerID)) + "." + strconv.FormatInt(now.Unix(), 10)
	return "export." + text + "." + s.signature("voidwright-export|"+text)
}

func (s *Service) VerifyExportTicket(ticket string, now time.Time) (playerID string, err error) {
	parts := strings.Split(ticket, ".")
	if len(parts) != 4 || parts[0] != "export" || !hmac.Equal([]byte(parts[3]), []byte(s.signature("voidwright-export|"+parts[1]+"."+parts[2]))) {
		return "", ErrInvalidToken
	}
	id, err := base64.RawURLEncoding.DecodeString(parts[1])
	issued, err2 := strconv.ParseInt(parts[2], 10, 64)
	if err != nil || err2 != nil || now.Sub(time.Unix(issued, 0)).Abs() > exportTicketLife {
		return "", ErrInvalidToken
	}
	return string(id), nil
}
