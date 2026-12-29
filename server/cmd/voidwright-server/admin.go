package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"runtime/debug"
	"strconv"
	"sync"
	"time"

	"github.com/jackwhelan/voidwright/server/internal/auth"
	"github.com/jackwhelan/voidwright/server/internal/catalog"
	"github.com/jackwhelan/voidwright/server/internal/sim"
)

const usage = `usage:
  voidwright-server                                   run the server
  voidwright-server give-credits <callsign> <amount>  give a player credits on the running server
  voidwright-server economy-report [days]             where credits came from and went (default 7 days)
  voidwright-server simulate-economy [players] [days] test the game's economy with scripted players
                                                      (default 3, 20 and 50 players for 30 days)`

// runCommand runs one of the commands in usage. Those about the live game talk to the
// running server, which holds player state in memory: changing the database directly
// would be overwritten.
func runCommand(args []string, baseURL, secret string, out io.Writer) error {
	switch {
	case args[0] == "give-credits" && len(args) == 3:
		amount, err := strconv.ParseInt(args[2], 10, 64)
		if err != nil {
			return fmt.Errorf("%q is not a whole number of credits", args[2])
		}
		var res struct {
			Callsign string `json:"callsign"`
			Credits  int64  `json:"credits"`
		}
		if err := callServer(baseURL+"/api/admin/credits", secret, map[string]any{"callsign": args[1], "credits": amount}, &res); err != nil {
			return err
		}
		fmt.Fprintf(out, "Gave %d cr to %s. New balance: %d cr.\n", amount, res.Callsign, res.Credits)
		return nil
	case args[0] == "economy-report" && len(args) <= 2:
		nums, err := numbers(args[1:], 7)
		if err != nil {
			return err
		}
		var report sim.EconomyReport
		if err := callServer(baseURL+"/api/admin/economy", secret, map[string]any{"days": nums[0]}, &report); err != nil {
			return err
		}
		report.Print(out)
		return nil
	case args[0] == "simulate-economy" && len(args) <= 3:
		nums, err := numbers(args[1:], 0, 30)
		if err != nil {
			return err
		}
		return simulateEconomy(nums[0], nums[1], out)
	}
	return errors.New(usage)
}

// numbers reads optional whole-number arguments, using defaults for those left out.
func numbers(args []string, defaults ...int) ([]int, error) {
	for i, a := range args {
		n, err := strconv.Atoi(a)
		if err != nil || n < 1 {
			return nil, fmt.Errorf("%q is not a whole number above 0", a)
		}
		defaults[i] = n
	}
	return defaults, nil
}

// simulateEconomy never touches the running server or its database.
func simulateEconomy(players, days int, out io.Writer) error {
	sizes := []int{3, 20, 50}
	if players > 0 {
		sizes = []int{players}
	}
	results, errs := make([]*sim.SimulateResult, len(sizes)), make([]error, len(sizes))
	defer debug.SetGCPercent(debug.SetGCPercent(400)) // little memory in use, so trade some for speed
	var wg sync.WaitGroup
	for i, n := range sizes {
		wg.Add(1)
		go func() {
			defer wg.Done()
			results[i], errs[i] = sim.Simulate(sim.SimulateOptions{Players: n, Days: days, Seed: catalog.DefaultWorldSeed, FleetSize: 20})
		}()
	}
	wg.Wait()
	for i, r := range results {
		if errs[i] != nil {
			return errs[i]
		}
		if i > 0 {
			fmt.Fprintln(out, "\n----")
		}
		r.Print(out)
	}
	return nil
}

func callServer(url, secret string, body, into any) error {
	if err := auth.ValidateSecret(secret); err != nil {
		return err
	}
	raw, _ := json.Marshal(body)
	req, err := http.NewRequest(http.MethodPost, url, bytes.NewReader(raw))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+auth.NewService(secret).IssueAdminToken(time.Now()))
	// Never send the signed request through a proxy.
	client := &http.Client{Timeout: time.Minute, Transport: &http.Transport{}}
	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("could not reach the running server: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusForbidden {
		return errors.New("the server refused: AUTH_SECRET must match the one it is running with")
	}
	var failure struct {
		Error string `json:"error"`
	}
	if resp.StatusCode != http.StatusOK {
		into = &failure
	}
	if err := json.NewDecoder(resp.Body).Decode(into); err != nil {
		return fmt.Errorf("unexpected reply from the server (%s): is it running this version?", resp.Status)
	}
	if resp.StatusCode != http.StatusOK {
		return errors.New(failure.Error)
	}
	return nil
}
