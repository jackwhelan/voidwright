package push

import (
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jackwhelan/voidwright/server/internal/sim"
)

type fakeWorld struct {
	due        []sim.PhoneMessage
	told, gone []string
}

func (w *fakeWorld) PhoneMessagesDue() []sim.PhoneMessage { return w.due }
func (w *fakeWorld) PhoneTold(m sim.PhoneMessage, gone bool) {
	w.due = slices.DeleteFunc(slices.Clone(w.due), func(o sim.PhoneMessage) bool { return o.Token == m.Token })
	w.told = append(w.told, m.Token)
	if gone {
		w.gone = append(w.gone, m.Token)
	}
}

func testKey(t *testing.T) (*rsa.PrivateKey, string) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	der, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}
	js, _ := json.Marshal(map[string]string{"project_id": "game", "client_email": "me@game", "private_key": string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der}))})
	return key, string(js)
}

func TestMessagesReachFirebase(t *testing.T) {
	key, file := testKey(t)
	s, err := Open(" " + base64.StdEncoding.EncodeToString([]byte(file)) + "\n")
	if err != nil {
		t.Fatal(err)
	}
	signIns, broken := 0, true
	var sent []map[string]any
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/token" {
			signIns++
			parts := strings.Split(r.FormValue("assertion"), ".")
			sum := sha256.Sum256([]byte(parts[0] + "." + parts[1]))
			sig, _ := base64.RawURLEncoding.DecodeString(parts[2])
			claims, _ := base64.RawURLEncoding.DecodeString(parts[1])
			if rsa.VerifyPKCS1v15(&key.PublicKey, crypto.SHA256, sum[:], sig) != nil || !strings.Contains(string(claims), `"iss":"me@game"`) {
				t.Errorf("not signed by the key: %s", claims)
			}
			_, _ = w.Write([]byte(`{"access_token":"pass","expires_in":3599}`))
			return
		}
		if r.Header.Get("Authorization") != "Bearer pass" {
			t.Error("not signed in")
		}
		var m struct{ Message map[string]any }
		_ = json.NewDecoder(r.Body).Decode(&m)
		switch token := m.Message["token"]; {
		case token == "gone":
			w.WriteHeader(404)
			_, _ = w.Write([]byte(`{"error":{"code":404,"status":"NOT_FOUND","details":[{"@type":"type.googleapis.com/google.firebase.fcm.v1.FcmError","errorCode":"UNREGISTERED"}]}}`))
		case token == "odd":
			w.WriteHeader(400)
		case token == "fine" && broken:
			broken = false
			w.WriteHeader(503)
		default:
			sent = append(sent, m.Message)
		}
	}))
	defer ts.Close()
	s.tokenURL, s.sendURL = ts.URL+"/token", ts.URL+"/send"
	soon := time.Now().Add(time.Hour)
	w := &fakeWorld{due: []sim.PhoneMessage{{Token: "late", Until: time.Now().Add(-time.Minute)}, {Token: "gone"}, {Token: "odd"}, {Token: "fine", Kind: "raid", Title: "T", Text: "B", Tag: "online-1", Until: soon}}}
	s.round(context.Background(), w)
	if !slices.Equal(w.told, []string{"late", "gone", "odd"}) || !slices.Equal(w.gone, []string{"gone"}) {
		t.Fatalf("told %q, gone %q", w.told, w.gone)
	}
	s.round(context.Background(), w)
	if len(w.due) != 0 || len(sent) != 1 || signIns != 1 {
		t.Fatalf("%d left, %d sent, signed in %d times", len(w.due), len(sent), signIns)
	}
	js, _ := json.Marshal(sent[0])
	for _, part := range []string{`"channel_id":"raid"`, `"tag":"online-1"`, `"ttl":"3`, `"title":"T"`, `"game":"online"`} {
		if !strings.Contains(string(js), part) {
			t.Errorf("no %s in %s", part, js)
		}
	}
}

func TestKeysThatCannotWork(t *testing.T) {
	if s, err := Open("  "); s != nil || err != nil {
		t.Error("no key is fine", err)
	}
	for _, bad := range []string{"secret!", "c2VjcmV0", `{"project_id":"secret"}`, `{"project_id":"a","client_email":"b","private_key":"secret"}`} {
		if s, err := Open(bad); s != nil || err == nil || strings.Contains(err.Error(), "secret") {
			t.Errorf("%s: %v", bad, err)
		}
	}
}
