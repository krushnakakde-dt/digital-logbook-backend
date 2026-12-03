// Command api is the Logsheet backend. One binary, a few sub-commands:
//
//	api serve                   run the HTTP server (default)
//	api migrate [up|down|status] run database migrations (default up)
//	api seed                    run the SQL files in seed/ in name order
//	api create-admin <username> make an admin user (asks for the password)
//	api backfill-reports        fill the report tables again from all submitted entries
package main

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"sort"
	"strings"
	"syscall"
	"time"

	"golang.org/x/term"

	"logsheet/internal/auth"
	"logsheet/internal/defs"
	"logsheet/internal/engine"
	"logsheet/internal/masters"
	"logsheet/internal/platform/config"
	"logsheet/internal/platform/db"
	"logsheet/internal/reports"
	"logsheet/internal/server"
	"logsheet/migrations"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	cmd := "serve"
	if len(args) > 0 {
		cmd, args = args[0], args[1:]
	}
	if cmd == "help" || cmd == "-h" || cmd == "--help" {
		fmt.Println("usage: api [serve | migrate [up|down|status] | seed | create-admin <username> | backfill-reports]")
		return nil
	}

	cfg, err := config.Load()
	if err != nil {
		return err
	}
	slog.SetDefault(slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: cfg.LogLevel})))

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	pool, err := db.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()

	switch cmd {
	case "serve":
		return serve(ctx, cfg, pool)
	case "migrate":
		sub := "up"
		if len(args) > 0 {
			sub = args[0]
		}
		if sub != "up" && sub != "down" && sub != "status" {
			return fmt.Errorf("migrate: use up, down or status")
		}
		return db.Migrate(ctx, pool, migrations.FS, sub)
	case "seed":
		return seed(ctx, pool)
	case "backfill-reports":
		loader := defs.NewLoader(defs.NewService(pool, masters.NewService(pool)))
		n, err := reports.Backfill(ctx, pool, func(ctx context.Context, id int64) (engine.Schema, error) {
			lv, err := loader.Load(ctx, id)
			return lv.Schema, err
		})
		if err != nil {
			return err
		}
		fmt.Println("report tables filled from", n, "submitted entries")
		return nil
	case "create-admin":
		if len(args) != 1 {
			return errors.New("usage: api create-admin <username>")
		}
		return createAdmin(ctx, cfg, pool, args[0])
	default:
		return fmt.Errorf("unknown command %q (try: api help)", cmd)
	}
}

func serve(ctx context.Context, cfg config.Config, pool dbPool) error {
	srv := &http.Server{
		Addr:              cfg.HTTPAddr,
		Handler:           server.New(cfg, pool),
		ReadHeaderTimeout: 10 * time.Second,
	}
	errCh := make(chan error, 1)
	go func() {
		slog.Info("server started", "addr", cfg.HTTPAddr, "plant_tz", cfg.PlantTZName)
		errCh <- srv.ListenAndServe()
	}()
	select {
	case err := <-errCh:
		return err
	case <-ctx.Done():
		slog.Info("shutting down")
		shutCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		return srv.Shutdown(shutCtx)
	}
}

// seed runs every .sql file in the seed folder, in name order, each in its own transaction.
// Seed files must be safe to run again (use ON CONFLICT DO NOTHING).
func seed(ctx context.Context, pool dbPool) error {
	dir := "seed"
	if _, err := os.Stat(dir); err != nil {
		dir = filepath.Join("backend", "seed")
	}
	files, err := filepath.Glob(filepath.Join(dir, "*.sql"))
	if err != nil {
		return err
	}
	sort.Strings(files)
	if len(files) == 0 {
		fmt.Println("No seed files found in", dir)
		return nil
	}
	for _, f := range files {
		sqlText, err := os.ReadFile(f)
		if err != nil {
			return err
		}
		if _, err := pool.Exec(ctx, string(sqlText)); err != nil {
			return fmt.Errorf("%s: %w", f, err)
		}
		fmt.Println("seeded", f)
	}
	return nil
}

func createAdmin(ctx context.Context, cfg config.Config, pool dbPool, username string) error {
	in := bufio.NewReader(os.Stdin)
	fmt.Print("Full name (Enter to use the username): ")
	fullName, _ := in.ReadString('\n')

	pw1, err := readPassword(in, "Password: ")
	if err != nil {
		return err
	}
	pw2, err := readPassword(in, "Password again: ")
	if err != nil {
		return err
	}
	if pw1 != pw2 {
		return errors.New("the two passwords are not the same")
	}

	u, err := auth.NewService(pool, cfg.SessionTTL).CreateAdmin(ctx, username, fullName, pw1)
	if err != nil {
		return err
	}
	fmt.Printf("Admin %q created (id %d).\n", u.Username, u.ID)
	return nil
}

// readPassword hides the typing on a terminal. When input is piped, it reads one line.
func readPassword(in *bufio.Reader, prompt string) (string, error) {
	fmt.Print(prompt)
	fd := int(os.Stdin.Fd())
	if term.IsTerminal(fd) {
		b, err := term.ReadPassword(fd)
		fmt.Println()
		return string(b), err
	}
	line, err := in.ReadString('\n')
	if err != nil && line == "" {
		return "", err
	}
	return strings.TrimRight(line, "\r\n"), nil
}
