// Package push sends messages to phones through Firebase Cloud Messaging.
package push

import (
	"bytes"
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/jackwhelan/voidwright/server/internal/sim"
)

const (
	sendURL  = "https://fcm.googleapis.com/v1/projects/%s/messages:send"
	tokenURL = "https://oauth2.googleapis.com/token"
	scope    = "https://www.googleapis.com/auth/firebase.messaging"
	// How long a message that stays true waits for a phone that is off.
	keep  = 3 * 24 * time.Hour
	every = 20 * time.Second
)

// Service is a Firebase project. Its key is never logged or part of an error.
type Service struct {
	project, email string
	key            *rsa.PrivateKey
	client         *http.Client
	sendURL        string
	tokenURL       string
	access         string
	accessUntil    time.Time
	failing        bool
}

// Open reads the key of a service account: the JSON file from Firebase, as it is or in base64. It returns nil
// without one, as push messages are optional.
func Open(key string) (*Service, error) {
	key = strings.TrimSpace(key)
	if key == "" {
		return nil, nil
	}
	js := []byte(key)
	if key[0] != '{' {
		var err error
		if js, err = base64.StdEncoding.DecodeString(strings.Join(strings.Fields(key), "")); err != nil {
			return nil, errors.New("PUSH_KEY is not in base64")
		}
	}
	var account struct {
		Project string `json:"project_id"`
		Email   string `json:"client_email"`
		Key     string `json:"private_key"`
	}
	if json.Unmarshal(js, &account) != nil || account.Project == "" || account.Email == "" {
		return nil, errors.New("PUSH_KEY is not the key file of a Firebase service account")
	}
	block, _ := pem.Decode([]byte(account.Key))
	if block == nil {
		return nil, errors.New("PUSH_KEY has no private key")
	}
	parsed, err := x509.ParsePKCS8PrivateKey(block.Bytes)
	private, ok := parsed.(*rsa.PrivateKey)
	if err != nil || !ok {
		return nil, errors.New("PUSH_KEY has a private key that cannot be read")
	}
	return &Service{project: account.Project, email: account.Email, key: private, client: &http.Client{Timeout: 15 * time.Second},
		sendURL: fmt.Sprintf(sendURL, url.PathEscape(account.Project)), tokenURL: tokenURL}, nil
}

// World is where the messages come from.
type World interface {
	PhoneMessagesDue() []sim.PhoneMessage
	PhoneTold(m sim.PhoneMessage, gone bool)
}

// Run sends what is due until the context ends.
func (s *Service) Run(ctx context.Context, w World) {
	for {
		select {
		case <-ctx.Done():
			return
		case <-time.After(every):
		}
		s.round(ctx, w)
	}
}

// errLater is for trouble that may pass.
var errLater = errors.New("trying again later")

func (s *Service) round(ctx context.Context, w World) {
	for _, m := range w.PhoneMessagesDue() {
		if !m.Until.IsZero() && time.Now().After(m.Until) {
			w.PhoneTold(m, false)
			continue
		}
		gone, err := s.send(ctx, m)
		if errors.Is(err, errLater) {
			if !s.failing && ctx.Err() == nil { // once, not every round
				slog.Error("could not send a message to a phone", "err", err)
			}
			s.failing = true
			return // the rest is due again next time
		}
		s.failing = false
		if err != nil {
			slog.Error("a message to a phone was refused", "err", err)
		}
		w.PhoneTold(m, gone)
	}
}

// send reports whether the phone is not there any more.
func (s *Service) send(ctx context.Context, m sim.PhoneMessage) (gone bool, err error) {
	access, err := s.accessToken(ctx)
	if err != nil {
		return false, err
	}
	ttl := keep
	if !m.Until.IsZero() {
		ttl = max(time.Second, time.Until(m.Until))
	}
	body, _ := json.Marshal(map[string]any{"message": map[string]any{
		"token":        m.Token,
		"notification": map[string]any{"title": m.Title, "body": m.Text},
		"data":         map[string]string{"game": "online"},
		"android": map[string]any{
			"priority":     "HIGH", // or a sleeping phone shows it hours later
			"ttl":          fmt.Sprintf("%.0fs", ttl.Seconds()),
			"notification": map[string]any{"channel_id": m.Kind, "tag": m.Tag},
		},
	}})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.sendURL, bytes.NewReader(body))
	if err != nil {
		return false, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+access)
	status, answer, err := s.do(req)
	if err != nil {
		return false, err
	}
	var problem struct {
		Error struct {
			Status  string `json:"status"`
			Details []struct {
				ErrorCode string `json:"errorCode"`
			} `json:"details"`
		} `json:"error"`
	}
	_ = json.Unmarshal(answer, &problem)
	code := problem.Error.Status
	for _, d := range problem.Error.Details {
		if d.ErrorCode != "" {
			code = d.ErrorCode
		}
	}
	switch {
	case status < 300:
		return false, nil
	case code == "UNREGISTERED" || code == "SENDER_ID_MISMATCH": // the app was removed, or belongs to another project
		return true, nil
	case status == http.StatusBadRequest:
		return false, fmt.Errorf("Firebase answered %d %s", status, code)
	case status == http.StatusUnauthorized:
		s.access = ""
	}
	return false, fmt.Errorf("%w: Firebase answered %d %s", errLater, status, code)
}

// accessToken is what the key is exchanged for. It lasts an hour.
func (s *Service) accessToken(ctx context.Context) (string, error) {
	now := time.Now()
	if s.access != "" && now.Before(s.accessUntil) {
		return s.access, nil
	}
	part := func(v any) string {
		b, _ := json.Marshal(v)
		return base64.RawURLEncoding.EncodeToString(b)
	}
	claim := part(map[string]string{"alg": "RS256", "typ": "JWT"}) + "." +
		part(map[string]any{"iss": s.email, "scope": scope, "aud": tokenURL, "iat": now.Unix(), "exp": now.Add(time.Hour).Unix()})
	sum := sha256.Sum256([]byte(claim))
	signature, err := rsa.SignPKCS1v15(rand.Reader, s.key, crypto.SHA256, sum[:])
	if err != nil {
		return "", fmt.Errorf("%w: PUSH_KEY cannot sign", errLater)
	}
	form := url.Values{"grant_type": {"urn:ietf:params:oauth:grant-type:jwt-bearer"}, "assertion": {claim + "." + base64.RawURLEncoding.EncodeToString(signature)}}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.tokenURL, strings.NewReader(form.Encode()))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	status, answer, err := s.do(req)
	if err != nil {
		return "", err
	}
	var got struct {
		Access  string `json:"access_token"`
		Seconds int    `json:"expires_in"`
	}
	if status >= 300 || json.Unmarshal(answer, &got) != nil || got.Access == "" {
		return "", fmt.Errorf("%w: Google answered %d to PUSH_KEY: check that the key was not deleted, and the server's clock", errLater, status)
	}
	s.access, s.accessUntil = got.Access, now.Add(time.Duration(got.Seconds)*time.Second-time.Minute)
	return s.access, nil
}

func (s *Service) do(req *http.Request) (int, []byte, error) {
	resp, err := s.client.Do(req)
	if err != nil {
		return 0, nil, fmt.Errorf("%w: %w", errLater, err)
	}
	defer resp.Body.Close()
	answer, err := io.ReadAll(io.LimitReader(resp.Body, 1<<16))
	if err != nil {
		return 0, nil, fmt.Errorf("%w: %w", errLater, err)
	}
	return resp.StatusCode, answer, nil
}
