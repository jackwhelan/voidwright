package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"runtime/debug"
	"slices"
	"strconv"
	"strings"
	"sync"
	"text/tabwriter"
	"time"

	"github.com/jackwhelan/voidwright/server/internal/alert"
	"github.com/jackwhelan/voidwright/server/internal/auth"
	"github.com/jackwhelan/voidwright/server/internal/catalog"
	"github.com/jackwhelan/voidwright/server/internal/sim"
	"github.com/jackwhelan/voidwright/server/internal/store"
)

const usage = `usage:
  voidwright-server                                   run the server
  voidwright-server give-credits <callsign> <amount>  give a player credits on the running server
  voidwright-server give-item <callsign> <item> [quantity]
                                                      give a player goods, a module or a ship
  voidwright-server list-items [search]               the ID of every item give-item can give
  voidwright-server reveal-map <callsign> [on|off]    show a player the whole map, or stop
  voidwright-server instant-jump <callsign> [on|off]  let a player jump anywhere on their map, at once
                                                      and without fuel, or stop
  voidwright-server reports [all]                     what players reported and nobody has dealt with, or
                                                      everything reported in the last 30 days
  voidwright-server close-report <report>             mark a report as dealt with, by its ID in reports
  voidwright-server remove-chat <message>             take a message away, by its ID in reports
  voidwright-server rename-station <station> [name]   give a station another name, or a plain one
  voidwright-server rename-contract <contract>        give a contract a plain title
  voidwright-server rename-pilot <callsign>           give a pilot a plain callsign. They can choose another
  voidwright-server mute <callsign> <hours|off>       keep a player out of chat, or let them back
                                                      After any of these five you can add: because
                                                      <reason>. The player sees it
  voidwright-server ban <callsign> <hours|forever|off> [reason]
                                                      keep a player out of the game, or let them back.
                                                      They see the reason
  voidwright-server chat <on|off>                     open or close chat for everyone
  voidwright-server export-player <callsign>          print everything kept about a player, when they ask
                                                      for it. Save it with > data.json
  voidwright-server delete-account <callsign> yes     erase a player for good, when they ask for it
  voidwright-server test-alert                        send a test message to the channel in ALERT_URL
  voidwright-server economy-report [days]             where credits came from and went (default 7 days)
  voidwright-server exchange-allowance <percent|auto> fix how much the exchange buys from each player, as a
                                                      percentage of normal, or let the server adjust it
  voidwright-server sky [start comet|start nova|stop|pause|resume]
                                                      what happens in the sky now, or start or stop it. With
                                                      pause, no comet or supernova comes until resume
  voidwright-server simulate-economy [players] [days] [run] [stop|monuments] [no-wards] [no-ports] [veterans]
                                                      test the game's economy with scripted players
                                                      (default 3, 20 and 50 players for 30 days). Each
                                                      run number is played with other dice. With
                                                      stop, one in five soon buys nothing more,
                                                      or with monuments nothing else. With
                                                      no-wards, nobody builds wards, and with
                                                      no-ports, nobody builds spaceports
  voidwright-server simulate-plans <scenario|all> [runs]
                                                      test the prices planned in docs/plans/, which the
                                                      game does not have yet (default 3 runs)
  voidwright-server new-world yes                     delete every account and everything built, and start
                                                      again. Stop the server and make a backup first`

var switches = map[string]string{"reveal-map": sim.SwitchMap, "instant-jump": sim.SwitchJump}

// runCommand runs one of the commands in usage. Those about the live game talk to the
// running server, which holds player state in memory: changing the database directly
// would be overwritten.
func runCommand(args []string, baseURL, secret string, out io.Writer) error {
	reason := ""
	switch args[0] {
	case "remove-chat", "rename-station", "rename-contract", "rename-pilot", "mute":
		if i := slices.Index(args, "because"); i > 0 {
			args, reason = args[:i], strings.Join(args[i+1:], " ")
		}
	}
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
	case args[0] == "give-item" && (len(args) == 3 || len(args) == 4):
		nums, err := numbers(args[3:], 1)
		if err != nil {
			return err
		}
		return tellServer(baseURL+"/api/admin/item", secret, map[string]any{"callsign": args[1], "itemId": args[2], "quantity": nums[0]}, out)
	case args[0] == "list-items" && len(args) <= 2:
		return listItems(strings.Join(args[1:], ""), out)
	case switches[args[0]] != "" && (len(args) == 2 || len(args) == 3 && (args[2] == "on" || args[2] == "off")):
		on := len(args) == 2 || args[2] == "on"
		return tellServer(baseURL+"/api/admin/switch", secret, map[string]any{"callsign": args[1], "name": switches[args[0]], "on": on}, out)
	case (args[0] == "reports" || args[0] == "chat-reports") && (len(args) == 1 || len(args) == 2 && args[1] == "all"):
		return listReports(baseURL, secret, len(args) == 2, out)
	case args[0] == "close-report" && len(args) == 2:
		return tellServer(baseURL+"/api/admin/close-report", secret, map[string]any{"id": args[1]}, out)
	case args[0] == "rename-station" && len(args) >= 2:
		return tellServer(baseURL+"/api/admin/rename", secret, map[string]any{"kind": store.ReportStation, "id": args[1], "name": strings.Join(args[2:], " "), "reason": reason}, out)
	case args[0] == "rename-contract" && len(args) == 2:
		return tellServer(baseURL+"/api/admin/rename", secret, map[string]any{"kind": store.ReportContract, "id": args[1], "reason": reason}, out)
	case args[0] == "rename-pilot" && len(args) == 2:
		return tellServer(baseURL+"/api/admin/rename", secret, map[string]any{"kind": store.ReportPilot, "id": args[1], "reason": reason}, out)
	case args[0] == "ban" && len(args) >= 3:
		hours := 0
		switch args[2] {
		case "off":
		case "forever":
			hours = sim.Forever
		default:
			nums, err := numbers(args[2:3], 0)
			if err != nil {
				return err
			}
			hours = nums[0]
		}
		return tellServer(baseURL+"/api/admin/ban", secret, map[string]any{"callsign": args[1], "hours": hours, "reason": strings.Join(args[3:], " ")}, out)
	case args[0] == "chat" && len(args) == 2 && (args[1] == "on" || args[1] == "off"):
		return tellServer(baseURL+"/api/admin/chat", secret, map[string]any{"open": args[1] == "on"}, out)
	case args[0] == "mute" && len(args) == 3:
		hours := 0
		if args[2] != "off" {
			nums, err := numbers(args[2:], 0)
			if err != nil {
				return err
			}
			hours = nums[0]
		}
		return tellServer(baseURL+"/api/admin/mute", secret, map[string]any{"callsign": args[1], "hours": hours, "reason": reason}, out)
	case args[0] == "remove-chat" && len(args) == 2:
		return tellServer(baseURL+"/api/admin/remove-chat", secret, map[string]any{"messageId": args[1], "reason": reason}, out)
	case args[0] == "export-player" && len(args) == 2:
		var export json.RawMessage
		if err := callServer(baseURL+"/api/admin/export", secret, map[string]any{"callsign": args[1]}, &export); err != nil {
			return err
		}
		var pretty bytes.Buffer
		if err := json.Indent(&pretty, export, "", "  "); err != nil {
			return err
		}
		_, err := fmt.Fprintln(out, pretty.String())
		return err
	case args[0] == "delete-account" && (len(args) == 2 || len(args) == 3):
		if len(args) != 3 || args[2] != "yes" {
			return fmt.Errorf("this erases %s and everything they have, for good. To go on, run: voidwright-server delete-account %s yes", args[1], args[1])
		}
		return tellServer(baseURL+"/api/admin/delete-account", secret, map[string]any{"callsign": args[1]}, out)
	case args[0] == "test-alert" && len(args) == 1:
		return testAlert(os.Getenv("ALERT_URL"), out)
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
	case args[0] == "exchange-allowance" && len(args) == 2:
		percent := 0 // automatic
		if args[1] != "auto" {
			nums, err := numbers(args[1:], 0)
			if err != nil {
				return err
			}
			percent = nums[0]
		}
		return tellServer(baseURL+"/api/admin/allowance", secret, map[string]any{"percent": percent}, out)
	case args[0] == "sky" && len(args) <= 3:
		do, kind := sim.SkyShow, ""
		if len(args) > 1 {
			do = args[1]
		}
		if len(args) > 2 {
			kind = args[2]
		}
		return tellServer(baseURL+"/api/admin/sky", secret, map[string]any{"do": do, "kind": kind}, out)
	case args[0] == "simulate-economy":
		opts, args := sim.SimulateOptions{}, args[1:]
		for ; len(args) > 0; args = args[:len(args)-1] {
			if last := args[len(args)-1]; last == "stop" {
				opts.Stop = true
			} else if last == "monuments" {
				opts.Stop, opts.Monuments = true, true
			} else if last == "no-wards" {
				opts.NoWards = true
			} else if last == "no-ports" {
				opts.NoPorts = true
			} else if last == "veterans" {
				opts.Veterans = true
			} else {
				break
			}
		}
		if len(args) > 3 {
			return errors.New(usage)
		}
		nums, err := numbers(args, 0, 30, 1)
		if err != nil {
			return err
		}
		opts.Players, opts.Days, opts.Run = nums[0], nums[1], nums[2]-1
		return simulateEconomy(opts, out)
	case args[0] == "simulate-plans" && len(args) <= 3:
		if len(args) == 2 && args[1] == "governors" {
			sim.PrintGovernors(out)
			return nil
		}
		nums, err := numbers(args[min(2, len(args)):], 3)
		if err != nil {
			return err
		}
		defer debug.SetGCPercent(debug.SetGCPercent(400))
		return sim.SimulatePlans(args[1:min(2, len(args))], nums[0], catalog.DefaultWorldSeed, out)
	case args[0] == "new-world" && len(args) <= 2:
		if len(args) != 2 || args[1] != "yes" {
			return errors.New("this deletes every account, ship, station and colony, for good. Stop the server, make a backup, then run: voidwright-server new-world yes")
		}
		return newWorld(baseURL, out)
	}
	return errors.New(usage)
}

func testAlert(address string, out io.Writer) error {
	channel, err := alert.Open(address)
	if err != nil {
		return err
	}
	if channel == nil {
		return errors.New("ALERT_URL is not set, so the server sends no alerts: see docs/DEPLOYMENT.md")
	}
	if _, err := channel.SendNow(context.Background(), "👋 This is a test. Voidwright's alerts arrive here."); err != nil {
		return err
	}
	fmt.Fprintln(out, "Sent. Look in the channel.")
	return nil
}

// tellServer has the running server do something and prints what it says it did.
func tellServer(url, secret string, body any, out io.Writer) error {
	var res struct {
		Result string `json:"result"`
	}
	if err := callServer(url, secret, body, &res); err != nil {
		return err
	}
	fmt.Fprintln(out, res.Result+".")
	return nil
}

// listReports prints each reported text once, newest first, with everyone who reported it and what
// can be done about it.
func btoi(b bool) int {
	if b {
		return 1
	}
	return 0
}

func listReports(baseURL, secret string, all bool, out io.Writer) error {
	var res struct {
		Reports []store.Report `json:"reports"`
	}
	if err := callServer(baseURL+"/api/admin/reports", secret, map[string]any{}, &res); err != nil {
		return err
	}
	var order []string
	by := map[string][]store.Report{}
	for _, r := range res.Reports {
		if r.ClosedAtMs > 0 && !all {
			continue
		}
		if by[r.MessageID] == nil {
			order = append(order, r.MessageID)
		}
		by[r.MessageID] = append(by[r.MessageID], r)
	}
	if len(order) == 0 {
		fmt.Fprintln(out, map[bool]string{false: "No open reports.", true: "No reports in the last 30 days."}[all])
		return nil
	}
	isDanger := func(r store.Report) bool { return r.Reason == store.ReasonDanger && r.ClosedAtMs == 0 }
	slices.SortStableFunc(order, func(a, b string) int { // what cannot wait comes first
		return btoi(slices.ContainsFunc(by[b], isDanger)) - btoi(slices.ContainsFunc(by[a], isDanger))
	})
	for _, id := range order {
		m := by[id][0]
		what, fix := "message in "+m.Channel+" chat", "remove-chat "+m.TargetID
		switch m.Kind {
		case store.ReportStation:
			what, fix = "station name", "rename-station "+m.TargetID
		case store.ReportContract:
			what, fix = "contract title", "rename-contract "+m.TargetID
		case store.ReportPilot:
			what, fix = "callsign", "rename-pilot "+m.ReportedCallsign
		}
		fmt.Fprintf(out, "%s  %s, %s: %q\n", time.UnixMilli(m.CreatedAtMs).UTC().Format("2006-01-02 15:04 UTC"), m.ReportedCallsign, what, m.Text)
		for _, r := range by[id] {
			fmt.Fprintf(out, "    %s, reported by %s\n", r.Reason, r.ReporterCallsign)
		}
		if m.ClosedAtMs > 0 {
			fmt.Fprintln(out, "    dealt with")
		} else {
			fmt.Fprintf(out, "    To act: %s    Or: close-report %s\n", fix, m.ID)
		}
	}
	return nil
}

func listItems(search string, out io.Writer) error {
	search = strings.ToLower(search)
	tw := tabwriter.NewWriter(out, 0, 0, 2, ' ', 0)
	fmt.Fprintln(tw, "ID\tNAME\tKIND")
	found := false
	for _, it := range catalog.Items() {
		if strings.Contains(strings.ToLower(it.ID+" "+it.Name+" "+it.Kind), search) {
			fmt.Fprintf(tw, "%s\t%s\t%s\n", it.ID, it.Name, it.Kind)
			found = true
		}
	}
	if !found {
		return fmt.Errorf("no item matches %q", search)
	}
	return tw.Flush()
}

// newWorld empties the database. A running server would save its players again, so it must be stopped.
func newWorld(baseURL string, out io.Writer) error {
	client := &http.Client{Timeout: 5 * time.Second, Transport: &http.Transport{}}
	if resp, err := client.Get(baseURL + "/healthz"); err == nil {
		_ = resp.Body.Close()
		return errors.New("the server is running: stop it first")
	}
	ctx := context.Background()
	st, err := configuredStore(ctx)
	if err != nil {
		return err
	}
	defer st.Close()
	players, err := st.ListPlayers(ctx)
	if err != nil {
		return err
	}
	if err := st.ClearWorld(ctx); err != nil {
		return err
	}
	fmt.Fprintf(out, "Deleted %d accounts and everything they had. The next start makes a new world.\n", len(players))
	return nil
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
func simulateEconomy(opts sim.SimulateOptions, out io.Writer) error {
	opts.Seed, opts.FleetSize = catalog.DefaultWorldSeed, 20
	sizes := []int{3, 20, 50}
	if opts.Players > 0 {
		sizes = []int{opts.Players}
	}
	results, errs := make([]*sim.SimulateResult, len(sizes)), make([]error, len(sizes))
	defer debug.SetGCPercent(debug.SetGCPercent(400)) // little memory in use, so trade some for speed
	var wg sync.WaitGroup
	for i, n := range sizes {
		wg.Add(1)
		go func() {
			defer wg.Done()
			opts := opts
			opts.Players = n
			results[i], errs[i] = sim.Simulate(opts)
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
