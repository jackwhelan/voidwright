package auth

import "testing"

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
	if !rl.Allow("a") || !rl.Allow("a") || rl.Allow("a") {
		t.Fatalf("token bucket burst semantics broken")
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
