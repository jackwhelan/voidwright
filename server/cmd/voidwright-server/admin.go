package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"time"

	"github.com/jackwhelan/voidwright/server/internal/auth"
)

const usage = `usage:
  voidwright-server                                   run the server
  voidwright-server give-credits <callsign> <amount>  give a player credits on the running server`

// runCommand talks to the running server, which holds player state in memory: changing
// the database directly would be overwritten.
func runCommand(args []string, baseURL, secret string, out io.Writer) error {
	if args[0] != "give-credits" || len(args) != 3 {
		return errors.New(usage)
	}
	amount, err := strconv.ParseInt(args[2], 10, 64)
	if err != nil {
		return fmt.Errorf("%q is not a whole number of credits", args[2])
	}
	if err := auth.ValidateSecret(secret); err != nil {
		return err
	}
	body, _ := json.Marshal(map[string]interface{}{"callsign": args[1], "credits": amount})
	req, err := http.NewRequest(http.MethodPost, baseURL+"/api/admin/credits", bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+auth.NewService(secret).IssueAdminToken(time.Now()))
	// Never send the signed request through a proxy.
	client := &http.Client{Timeout: 10 * time.Second, Transport: &http.Transport{}}
	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("could not reach the running server: %w", err)
	}
	defer resp.Body.Close()
	var res struct {
		Callsign string `json:"callsign"`
		Credits  int64  `json:"credits"`
		Error    string `json:"error"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&res); err != nil {
		return fmt.Errorf("unexpected reply from the server (%s): is it running this version?", resp.Status)
	}
	if resp.StatusCode != http.StatusOK {
		if resp.StatusCode == http.StatusForbidden {
			return errors.New("the server refused: AUTH_SECRET must match the one it is running with")
		}
		return errors.New(res.Error)
	}
	fmt.Fprintf(out, "Gave %d cr to %s. New balance: %d cr.\n", amount, res.Callsign, res.Credits)
	return nil
}
