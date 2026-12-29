package auth

import (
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

	tok := svc.IssueToken("p-1", "Pilot_01")
	pid, gotCS, err := svc.VerifyToken(tok)
	if err != nil || pid != "p-1" || gotCS != "Pilot_01" {
		t.Fatalf("VerifyToken failed: %q %q %v", pid, gotCS, err)
	}
	if _, _, err := svc.VerifyToken(tok + "tamper"); err == nil {
		t.Fatalf("expected tampered token rejected")
	}

	h, err := HashPassword("void123")
	if err != nil || !CheckPassword(h, "void123") || CheckPassword(h, "wrong") {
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
	if _, _, err := svc.VerifyToken(admin); err == nil {
		t.Error("admin token worked as a player login")
	}
	for name, tok := range map[string]string{
		"player token": svc.IssueToken("p1", "admin"),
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
