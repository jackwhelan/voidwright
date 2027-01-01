package auth

import (
	"strings"
	"testing"
	"time"
)

func TestAuthTokensAndLimiter(t *testing.T) {
	svc := NewService("super-secret-voidwright-key-1234")
	cs, err := SanitizeCallsign("Pilot_01")
	if err != nil || cs != "Pilot_01" {
		t.Fatalf("unexpected callsign result: %q %v", cs, err)
	}
	if _, err := SanitizeCallsign("<script>x</script>"); err == nil {
		t.Fatalf("expected XSS callsign rejected")
	}

	now := time.Now()
	tok := svc.IssueToken("p-1", "Pilot_01", 3, now)
	got, err := svc.VerifyToken(tok)
	if err != nil || got.PlayerID != "p-1" || got.Callsign != "Pilot_01" || got.Epoch != 3 || got.IssuedAt.Unix() != now.Unix() {
		t.Fatalf("VerifyToken failed: %+v %v", got, err)
	}
	if _, err := svc.VerifyToken(tok + "tamper"); err == nil {
		t.Fatalf("expected tampered token rejected")
	}

	// From before sign-ins had an epoch.
	if got, err := svc.VerifyToken(svc.sign("p-1|Pilot_01|1700000000")); err != nil || got.Epoch != 0 || got.PlayerID != "p-1" {
		t.Errorf("an old token: %+v %v", got, err)
	}

	if _, err := HashPassword("seven77"); err == nil {
		t.Error("accepted 7 characters")
	}
	h, err := HashPassword("void-123")
	if err != nil || !CheckPassword(h, "void-123") || CheckPassword(h, "wrong") {
		t.Fatalf("bcrypt check failed")
	}

	rl := NewTokenBucket(1, 2)
	for i, want := range []bool{true, true, false} {
		if rl.Allow("a") != want {
			t.Fatalf("attempt %d with a burst of 2: allowed = %v", i+1, !want)
		}
	}
}

func TestValidateSecret(t *testing.T) {
	for _, bad := range []string{"", "   ", "short", "change-me-in-production-32-chars", " replace-with-random-32-plus-byte-secret "} {
		if ValidateSecret(bad) == nil {
			t.Errorf("accepted %q", bad)
		}
	}
	if err := ValidateSecret("0123456789abcdef0123456789abcdef"); err != nil {
		t.Errorf("rejected a good secret: %v", err)
	}
}

func TestAdminTokensAreSeparateAndExpire(t *testing.T) {
	svc, now := NewService("super-secret-voidwright-key-1234"), time.Now()
	admin := svc.IssueAdminToken(now)
	if err := svc.VerifyAdminToken(admin, now); err != nil {
		t.Fatalf("valid admin token rejected: %v", err)
	}
	if _, err := svc.VerifyToken(admin); err == nil {
		t.Error("admin token worked as a player login")
	}
	for name, tok := range map[string]string{
		"player token": svc.IssueToken("p1", "admin", 0, now),
		"expired":      svc.IssueAdminToken(now.Add(-2 * time.Minute)),
		"future":       svc.IssueAdminToken(now.Add(2 * time.Minute)),
		"tampered":     admin + "x",
		"empty":        "",
	} {
		if svc.VerifyAdminToken(tok, now) == nil {
			t.Errorf("%s accepted as admin", name)
		}
	}
}

func TestRecoveryCodes(t *testing.T) {
	code, hash := NewRecoveryCode()
	if other, _ := NewRecoveryCode(); other == code {
		t.Fatal("the same code twice")
	}
	typed := strings.ToLower(strings.ReplaceAll(code, "-", " "))
	typed = strings.NewReplacer("0", "o", "1", "l").Replace(typed) // as some people read them
	if len(code) != 19 || !CheckRecoveryCode(hash, code) || !CheckRecoveryCode(hash, typed) {
		t.Errorf("%q does not open what it was made for", code)
	}
	for _, bad := range []string{"", code[1:], code + "0", "0000-0000-0000-0000"} {
		if CheckRecoveryCode(hash, bad) {
			t.Errorf("%q accepted", bad)
		}
	}
	if CheckRecoveryCode("", "") || CheckRecoveryCode("", code) {
		t.Error("an account without a code let someone in")
	}
}

func TestExportTicketsAreSeparateAndExpire(t *testing.T) {
	svc, now := NewService("super-secret-voidwright-key-1234"), time.Now()
	ticket := svc.IssueExportTicket("p-1", now)
	if id, err := svc.VerifyExportTicket(ticket, now.Add(time.Minute)); err != nil || id != "p-1" {
		t.Errorf("a fresh ticket: %q %v", id, err)
	}
	if _, err := svc.VerifyToken(ticket); err == nil {
		t.Error("a ticket worked as a sign-in")
	}
	for name, bad := range map[string]string{"player token": svc.IssueToken("p-1", "A", 0, now), "expired": svc.IssueExportTicket("p-1", now.Add(-time.Hour)), "tampered": ticket + "x", "empty": ""} {
		if _, err := svc.VerifyExportTicket(bad, now); err == nil {
			t.Errorf("%s accepted", name)
		}
	}
}
