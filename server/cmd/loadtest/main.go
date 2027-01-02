// Command loadtest measures a server with many pilots who play. It makes a world of its own, starts a
// server on it, lets the pilots play for a while and reports. It cannot be pointed at a running server,
// so it never touches the live world. See docs/plans/load-tests.md.
//
//	go build -o /tmp/server ./cmd/voidwright-server
//	go run ./cmd/loadtest -server /tmp/server -players 25,50,100 -systems 100
package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"log/slog"
	"maps"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/jackwhelan/voidwright/server/internal/auth"
	"github.com/jackwhelan/voidwright/server/internal/catalog"
	"github.com/jackwhelan/voidwright/server/internal/sim"
	"github.com/jackwhelan/voidwright/server/internal/store"
)

// The mix of docs/plans/launch.md, a guess at what pilots will do.
const defaultMix = "miner=30,trader=20,fighter=20,settler=15,traveller=10,idler=5"

var roles = map[string]func(*bot){"miner": mine, "trader": trade, "fighter": fight, "settler": settle, "traveller": travel, "idler": idle, "viewer": view}

type options struct {
	server, mix, cpus, profile, dir string
	players                         []int
	last                            time.Duration
	restart, together               bool
	world                           sim.LoadWorld
}

func main() {
	var o options
	var players string
	flag.StringVar(&o.server, "server", "", "the server program to measure")
	flag.StringVar(&o.mix, "mix", defaultMix, "roles and their shares")
	flag.StringVar(&players, "players", "100", "how many play, one step after the other")
	flag.DurationVar(&o.last, "for", 30*time.Second, "how long to measure each step")
	flag.IntVar(&o.world.Systems, "systems", 100, "how many systems the pilots are spread over")
	flag.IntVar(&o.world.Saved, "saved", 400, "other pilots, who are away")
	flag.IntVar(&o.world.Colonies, "colonies", 1000, "colonies of those who are away")
	flag.IntVar(&o.world.OneOwner, "one-owner", 0, "how many of the colonies belong to one of them")
	flag.IntVar(&o.world.Explored, "explored", 1500, "systems somebody has been to")
	flag.BoolVar(&o.world.SameShip, "same-ship", false, "everyone flies the same ship")
	flag.BoolVar(&o.restart, "restart", false, "at the end, restart the server and wait for everyone to come back")
	flag.BoolVar(&o.together, "together", false, "travellers all jump at the same moments")
	flag.StringVar(&o.cpus, "cpus", "", "processors the server may use, such as 0,1 (needs taskset)")
	flag.StringVar(&o.dir, "dir", "", "an empty folder for the world and the server's log, which then stay after the test")
	flag.StringVar(&o.profile, "profile", "", "file for a CPU profile of the server")
	flag.Parse()
	for _, s := range strings.Split(players, ",") {
		n, err := strconv.Atoi(s)
		if err != nil || n < 1 {
			fail(fmt.Errorf("-players: %q is no number of players", s))
		}
		o.players = append(o.players, n)
	}
	slices.Sort(o.players)
	if o.server == "" {
		fail(fmt.Errorf("-server is missing: build one with go build -o /tmp/server ./cmd/voidwright-server"))
	}
	if err := run(o); err != nil {
		fail(err)
	}
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, "loadtest:", err)
	os.Exit(1)
}

// assign gives each pilot a role, so that any first part of them has about the same mix.
func assign(mix string, n int) ([]string, error) {
	share, total := map[string]float64{}, 0.0
	for _, part := range strings.Split(mix, ",") {
		name, num, _ := strings.Cut(part, "=")
		v, err := strconv.ParseFloat(num, 64)
		if roles[name] == nil || err != nil || v <= 0 {
			return nil, fmt.Errorf("-mix: %q is not role=share, with one of %v", part, slices.Sorted(maps.Keys(roles)))
		}
		share[name] += v
		total += v
	}
	out, given := []string{}, map[string]float64{}
	for i := range n {
		best, lack := "", 0.0
		for _, name := range slices.Sorted(maps.Keys(share)) {
			if d := share[name]/total*float64(i+1) - given[name]; best == "" || d > lack {
				best, lack = name, d
			}
		}
		given[best]++
		out = append(out, best)
	}
	return out, nil
}

func run(o options) error {
	slog.SetDefault(slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelWarn})))
	var err error
	if o.dir == "" {
		if o.dir, err = os.MkdirTemp("", "voidwright-load-"); err != nil {
			return err
		}
		defer os.RemoveAll(o.dir)
	}
	if o.world.Roles, err = assign(o.mix, o.players[len(o.players)-1]); err != nil {
		return err
	}
	key := make([]byte, 32)
	_, _ = rand.Read(key)
	secret := hex.EncodeToString(key)

	from := time.Now()
	pilots, err := makeWorld(o, secret)
	if err != nil {
		return err
	}
	fmt.Printf("world: %d pilots away with %d colonies, %d systems explored, made in %.0f s\n", o.world.Saved, o.world.Colonies, o.world.Explored, time.Since(from).Seconds())

	port, err := freePort()
	if err != nil {
		return err
	}
	srv := &server{o: o, secret: secret, base: fmt.Sprintf("http://127.0.0.1:%d", port), port: port}
	took, err := srv.start()
	if err != nil {
		return err
	}
	defer srv.stop()
	fmt.Printf("server: started in %.1f s\n\n", took.Seconds())

	tokens := auth.NewService(secret)
	r := &run1{srv: srv, mix: o.mix, together: o.together, ctx: context.Background()}
	fmt.Println(header)
	for _, n := range o.players {
		for len(r.bots) < n {
			p := pilots[len(r.bots)]
			r.start(p, tokens.IssueToken(p.ID, p.Callsign, 0, time.Now()))
			time.Sleep(20 * time.Millisecond)
		}
		time.Sleep(5 * time.Second)
		r.measure(o.last).print()
	}
	r.printActions()
	if o.restart {
		if err := r.restart(); err != nil {
			return err
		}
	}
	r.stop()
	return nil
}

// makeWorld fills a new database. PostgreSQL is used if DATABASE_URL names an empty one, otherwise SQLite.
func makeWorld(o options, secret string) ([]sim.LoadPilot, error) {
	ctx := context.Background()
	var st store.Store
	var err error
	if url := os.Getenv("DATABASE_URL"); url != "" {
		st, err = store.OpenPostgres(ctx, url)
	} else {
		st, err = store.OpenSQLite(filepath.Join(o.dir, "world.db"))
	}
	if err != nil {
		return nil, err
	}
	defer st.Close()
	if old, err := st.ListPlayers(ctx); err != nil || len(old) > 0 {
		return nil, fmt.Errorf("the database must be empty, and has %d pilots (%v)", len(old), err)
	}
	w, err := sim.NewWorld(catalog.DefaultWorldSeed, 20, st)
	if err != nil {
		return nil, err
	}
	w.SetSurfaceSecret(secret)
	w.PlaceNPCs()
	return w.FillForLoadTest(ctx, st, o.world)
}

func freePort() (int, error) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return 0, err
	}
	defer l.Close()
	return l.Addr().(*net.TCPAddr).Port, nil
}

// server is the program being measured.
type server struct {
	o            options
	secret, base string
	port         int
	mu           sync.Mutex
	cmd          *exec.Cmd
}

func (s *server) start() (time.Duration, error) {
	args := []string{s.o.server}
	if s.o.cpus != "" {
		args = append([]string{"taskset", "-c", s.o.cpus}, args...)
	}
	cmd := exec.Command(args[0], args[1:]...)
	cmd.Env = append(os.Environ(), "AUTH_SECRET="+s.secret, fmt.Sprintf("PORT=%d", s.port), "ALERT_URL=", "MAX_PLAYERS=0", "DEVELOPMENT=1", "CPU_PROFILE="+s.o.profile)
	if s.o.cpus != "" {
		cmd.Env = append(cmd.Env, fmt.Sprintf("GOMAXPROCS=%d", len(strings.Split(s.o.cpus, ","))))
	}
	if os.Getenv("DATABASE_URL") != "" {
		cmd.Env = append(cmd.Env, "DB_DRIVER=postgres")
	} else {
		cmd.Env = append(cmd.Env, "DB_DRIVER=sqlite", "DB_PATH="+filepath.Join(s.o.dir, "world.db"))
	}
	cmd.Stderr = os.Stderr
	log, err := os.OpenFile(filepath.Join(s.o.dir, "server.log"), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return 0, err
	}
	cmd.Stdout = log
	from := time.Now()
	if err := cmd.Start(); err != nil {
		return 0, err
	}
	s.mu.Lock()
	s.cmd = cmd
	s.mu.Unlock()
	for time.Since(from) < 3*time.Minute {
		if r, err := http.Get(s.base + "/healthz"); err == nil {
			r.Body.Close()
			return time.Since(from), nil
		}
		time.Sleep(50 * time.Millisecond)
	}
	return 0, fmt.Errorf("the server did not start")
}

func (s *server) stop() time.Duration {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.cmd == nil {
		return 0
	}
	from := time.Now()
	_ = s.cmd.Process.Signal(syscall.SIGTERM)
	if err := s.cmd.Wait(); err != nil {
		fmt.Println("the server stopped badly:", err)
		log, _ := os.ReadFile(filepath.Join(s.o.dir, "server.log"))
		fmt.Println(string(log[max(0, len(log)-2000):]))
	}
	s.cmd = nil
	return time.Since(from)
}

// usage is what the server has used: processor seconds and memory in MB. Linux only, 0 elsewhere.
func (s *server) usage() (cpu, mem float64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.cmd == nil {
		return 0, 0
	}
	stat, _ := os.ReadFile(fmt.Sprintf("/proc/%d/stat", s.cmd.Process.Pid))
	_, rest, _ := strings.Cut(string(stat), ") ")
	if f := strings.Fields(rest); len(f) > 21 {
		user, _ := strconv.ParseFloat(f[11], 64)
		system, _ := strconv.ParseFloat(f[12], 64)
		pages, _ := strconv.ParseFloat(f[21], 64)
		return (user + system) / 100, pages * float64(os.Getpagesize()) / 1e6
	}
	return 0, 0
}

type metrics struct {
	P50    float64 `json:"beat_ms_p50"`
	P99    float64 `json:"beat_ms_p99"`
	Max    float64 `json:"beat_ms_max"`
	Wait   int     `json:"saves_waiting"`
	Lost   int     `json:"saves_lost"`
	Ledger int64   `json:"ledger_tx_total"`
}

func (s *server) metrics() (m metrics) {
	if r, err := http.Get(s.base + "/metrics"); err == nil {
		_ = json.NewDecoder(r.Body).Decode(&m)
		r.Body.Close()
	}
	return m
}

// size is that of an SQLite database in MB.
func (s *server) size() (mb float64) {
	files, _ := filepath.Glob(filepath.Join(s.o.dir, "world.db*"))
	for _, f := range files {
		if i, err := os.Stat(f); err == nil {
			mb += float64(i.Size()) / 1e6
		}
	}
	return mb
}
