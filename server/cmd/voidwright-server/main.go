package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"runtime/pprof"
	"strconv"
	"strings"
	"syscall"
	"time"
	_ "time/tzdata" // phones have quiet hours, and a container may not know the time zones

	"github.com/jackwhelan/voidwright/server/internal/alert"
	"github.com/jackwhelan/voidwright/server/internal/auth"
	"github.com/jackwhelan/voidwright/server/internal/catalog"
	"github.com/jackwhelan/voidwright/server/internal/net"
	"github.com/jackwhelan/voidwright/server/internal/push"
	"github.com/jackwhelan/voidwright/server/internal/sim"
	"github.com/jackwhelan/voidwright/server/internal/store"
	"github.com/jackwhelan/voidwright/server/internal/words"
)

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func envIntOr(key string, fallback int) int {
	if v := os.Getenv(key); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			return n
		}
	}
	return fallback
}

// openStore never falls back to another database: a misconfigured shard would
// otherwise run on an empty one and lose its players' progress.
func openStore(ctx context.Context, driver, path, url string) (store.Store, error) {
	switch driver {
	case "sqlite":
		return store.OpenSQLite(path)
	case "postgres":
		if url == "" {
			return nil, errors.New("DB_DRIVER=postgres needs DATABASE_URL")
		}
		return store.OpenPostgres(ctx, url)
	}
	return nil, fmt.Errorf("unknown DB_DRIVER %q: use sqlite or postgres", driver)
}

// publishedPassword was the default in docker-compose.yml, so everyone knows it.
const publishedPassword = "voidwright_dev_pw"

// checkDatabase refuses a database whose password anyone can look up, unless it is for development.
func checkDatabase(driver, url string, development bool) error {
	if driver == "postgres" && strings.Contains(url, ":"+publishedPassword+"@") && !development {
		return errors.New("the database still has the published password. Choose your own, as in docs/DEPLOYMENT.md, \"Changing the Database Password\"")
	}
	return nil
}

func configuredStore(ctx context.Context) (store.Store, error) {
	return openStore(ctx, envOr("DB_DRIVER", "sqlite"), envOr("DB_PATH", "./voidwright.db"), os.Getenv("DATABASE_URL"))
}

// diskUsed is about the fullest disk that the server or a local database writes to.
func diskUsed() float64 {
	return max(alert.DiskUsed("/"), alert.DiskUsed(filepath.Dir(envOr("DB_PATH", "./voidwright.db"))))
}

func main() {
	if len(os.Args) > 1 {
		baseURL := "http://127.0.0.1:" + envOr("PORT", "8080")
		if err := runCommand(os.Args[1:], baseURL, os.Getenv("AUTH_SECRET"), os.Stdout); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}
	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))
	slog.SetDefault(logger)
	if path := os.Getenv("CPU_PROFILE"); path != "" { // for load tests: go tool pprof reads it once the server stops
		f, err := os.Create(path)
		if err == nil {
			err = pprof.StartCPUProfile(f)
		}
		if err != nil {
			logger.Error("no CPU profile", "err", err)
		}
		defer pprof.StopCPUProfile()
	}
	port := envOr("PORT", "8080")
	driver := envOr("DB_DRIVER", "sqlite")
	worldSeed := uint32(envIntOr("WORLD_SEED", int(catalog.DefaultWorldSeed)))
	tickHz := envIntOr("TICK_HZ", 20)
	shardName := envOr("SHARD_NAME", "Voidwright Shard 1")
	corsOrigins := envOr("CORS_ORIGINS", "*")
	authSecret := os.Getenv("AUTH_SECRET")

	if err := auth.ValidateSecret(authSecret); err != nil {
		logger.Error("refusing to start", "err", err)
		os.Exit(1)
	}
	if err := checkDatabase(driver, os.Getenv("DATABASE_URL"), os.Getenv("DEVELOPMENT") == "1"); err != nil {
		logger.Error("refusing to start", "err", err)
		os.Exit(1)
	}

	st, err := configuredStore(context.Background())
	if err != nil {
		logger.Error("failed to open store", "driver", driver, "err", err)
		os.Exit(1)
	}
	defer st.Close()

	world, err := sim.NewWorld(worldSeed, tickHz, st)
	if err != nil {
		logger.Error("failed to initialize world", "err", err)
		os.Exit(1)
	}

	// Players know the world seed, so a secret is what keeps unexplored ground hidden.
	world.SetSurfaceSecret(authSecret)
	world.PlaceNPCs()

	filter := words.New(os.Getenv("BLOCKED_WORDS"), os.Getenv("ALLOWED_WORDS"))
	world.SetTextRule(func(text string, use sim.TextUse) string { return filter.Problem(text, words.Kind(use)) })

	srv := net.NewServer(world, st, auth.NewService(authSecret), shardName, corsOrigins, logger)
	srv.SetMaxPlayers(envIntOr("MAX_PLAYERS", 140))
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	srv.StartTickLoop(ctx)

	alerts, err := alert.Open(os.Getenv("ALERT_URL"))
	if err != nil {
		logger.Error("running without alerts", "err", err)
	}
	last, err := world.LastRun(ctx)
	if err != nil {
		logger.Error("cannot tell when the server last ran", "err", err)
	}
	go alerts.Run(ctx)
	alerts.Send(net.StartMessage(last, time.Now()))
	srv.StartWatch(ctx, alerts.Send, diskUsed)

	phones, err := push.Open(os.Getenv("PUSH_KEY"))
	if err != nil {
		logger.Error("running without push messages", "err", err)
	}
	if phones != nil {
		world.SetPush(true)
		go phones.Run(ctx, world)
	}

	httpSrv := &http.Server{
		Addr:              ":" + port,
		Handler:           srv.Handler(),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second, // for requests; game connections manage their own time
		IdleTimeout:       2 * time.Minute,
	}

	go func() {
		logger.Info("voidwright server listening", "addr", httpSrv.Addr, "driver", driver, "tickHz", tickHz, "seed", worldSeed)
		if err := httpSrv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			logger.Error("http server error", "err", err)
			os.Exit(1)
		}
	}()

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
	sig := <-sigCh
	logger.Info("shutting down gracefully", "signal", fmt.Sprint(sig))
	cancel()
	shutCtx, shutCancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer shutCancel()
	_ = httpSrv.Shutdown(shutCtx)
	world.MarkStopped()
	if err := world.FlushAll(); err != nil {
		logger.Error("stopped without saving everything", "err", err)
		os.Exit(1)
	}
}
