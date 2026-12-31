// Package alert sends short messages to the operator's private Discord channel.
package alert

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const (
	maxLength = 2000 // characters in one Discord message
	maxWait   = 5 * time.Minute
)

// Channel is where the messages go. Its address works like a password, so it is never logged or
// part of an error. A nil Channel sends nothing.
type Channel struct {
	address string
	client  *http.Client
	queue   chan string
	pause   time.Duration // before the first new attempt
}

// Open returns nil without an address, as alerts are optional.
func Open(address string) (*Channel, error) {
	address = strings.TrimSpace(address)
	if address == "" {
		return nil, nil
	}
	u, err := url.Parse(address)
	if err != nil || u.Host == "" || u.Scheme != "https" && u.Hostname() != "127.0.0.1" {
		return nil, errors.New("ALERT_URL is not a web address that starts with https://")
	}
	return &Channel{address: address, client: &http.Client{Timeout: 15 * time.Second}, queue: make(chan string, 50), pause: 2 * time.Second}, nil
}

// Send leaves a message to Run and returns at once.
func (c *Channel) Send(text string) {
	if c == nil {
		return
	}
	select {
	case c.queue <- text:
	default:
		slog.Error("an alert was dropped, as too many are waiting")
	}
}

// Run delivers what Send was given until the context ends. It tries each message for a while,
// because the trouble it is about may also keep it from leaving.
func (c *Channel) Run(ctx context.Context) {
	if c == nil {
		return
	}
	for {
		select {
		case <-ctx.Done():
			return
		case text := <-c.queue:
			if err := c.deliver(ctx, text); err != nil {
				slog.Error("could not send an alert", "err", err)
			}
		}
	}
}

func (c *Channel) deliver(ctx context.Context, text string) error {
	wait := c.pause
	for try := 1; ; try++ {
		after, err := c.SendNow(ctx, text)
		if err == nil || after < 0 || try == 8 {
			return err
		}
		select {
		case <-ctx.Done():
			return err
		case <-time.After(min(max(wait, after), maxWait)):
		}
		wait *= 2
	}
}

// SendNow tries once. After a failure it returns how long the channel asked to wait, or less than 0
// if trying again cannot help.
func (c *Channel) SendNow(ctx context.Context, text string) (time.Duration, error) {
	if r := []rune(text); len(r) > maxLength {
		text = string(r[:maxLength])
	}
	body, _ := json.Marshal(map[string]any{"content": text, "allowed_mentions": map[string]any{"parse": []string{}}})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.address, bytes.NewReader(body))
	if err != nil {
		return -1, errors.New("ALERT_URL cannot be used")
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.client.Do(req)
	if err != nil {
		var withAddress *url.Error
		if errors.As(err, &withAddress) {
			err = withAddress.Err
		}
		return 0, fmt.Errorf("could not reach the alert channel: %w", err)
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 1<<16))
	switch {
	case resp.StatusCode < 300:
		return 0, nil
	case resp.StatusCode == http.StatusTooManyRequests:
		seconds, _ := strconv.ParseFloat(resp.Header.Get("Retry-After"), 64)
		return time.Duration(max(0, seconds) * float64(time.Second)), errors.New("the alert channel asks to wait")
	case resp.StatusCode >= 500:
		return 0, fmt.Errorf("the alert channel answered %s", resp.Status)
	}
	return -1, fmt.Errorf("the alert channel refused the message (%s): check ALERT_URL", resp.Status)
}
