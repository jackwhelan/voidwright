package alert

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestMessagesArriveAfterTrouble(t *testing.T) {
	answers := []int{500, 429, 204, 204}
	got := make(chan string, 9)
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var m struct {
			Content  string `json:"content"`
			Mentions struct {
				Parse []string `json:"parse"`
			} `json:"allowed_mentions"`
		}
		if json.NewDecoder(r.Body).Decode(&m) != nil || m.Mentions.Parse == nil {
			t.Error("not a Discord message that mentions nobody")
		}
		status := answers[0]
		answers = answers[1:]
		w.WriteHeader(status)
		if status == 204 {
			got <- m.Content
		}
	}))
	defer ts.Close()
	c, err := Open(" " + ts.URL + "/secret-part ")
	if err != nil {
		t.Fatal(err)
	}
	c.pause = time.Millisecond
	ctx, stop := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() { defer close(done); c.Run(ctx) }()
	defer func() { stop(); <-done }() // or it writes to the log of the next test
	c.Send("one")
	c.Send(strings.Repeat("é", 3000))
	if m := <-got; m != "one" {
		t.Errorf("got %q", m)
	}
	if m := <-got; len([]rune(m)) != maxLength {
		t.Errorf("%d characters", len([]rune(m)))
	}
}

// The address lets anyone write to the channel, so it must not reach the log.
func TestAddressStaysSecret(t *testing.T) {
	var log bytes.Buffer
	old := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&log, nil)))
	defer slog.SetDefault(old)
	refuses := httptest.NewServer(http.NotFoundHandler())
	defer refuses.Close()
	gone := httptest.NewServer(http.NotFoundHandler())
	gone.Close()
	for _, base := range []string{refuses.URL, gone.URL} {
		c, err := Open(base + "/secret-part")
		if err != nil {
			t.Fatal(err)
		}
		c.pause = time.Millisecond
		if err := c.deliver(t.Context(), "x"); err == nil || strings.Contains(err.Error(), "secret-part") {
			t.Errorf("%s: %v", base, err)
		}
	}
	for _, bad := range []string{"http://discord.com/secret-part", "secret-part", "https://%zz/secret-part"} {
		if c, err := Open(bad); err == nil || c != nil || strings.Contains(err.Error(), "secret-part") {
			t.Errorf("%s: %v %v", bad, c, err)
		}
	}
	if c, err := Open(""); c != nil || err != nil {
		t.Error("alerts must be optional")
	}
	if strings.Contains(log.String(), "secret-part") {
		t.Error(log.String())
	}
}

func TestDiskUsed(t *testing.T) {
	if u := DiskUsed(t.TempDir()); u > 1 {
		t.Error(u)
	}
	if DiskUsed("/no/such/place") != -1 {
		t.Error("a missing path has no disk")
	}
}
