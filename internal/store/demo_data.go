package store

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/backbar-dev/circuit/sqlitex"
	"github.com/backbar-dev/circuit/wallclock"
)

// ErrDemoExists lets a serving process reuse a database. The offline
// command must instead refuse it, without even opening SQLite.
var ErrDemoExists = errors.New("the demonstration database already exists")

// PrepareDemoData builds a closed database next to its final path. Only the
// app's reserved .demo-new files may be replaced after an interrupted build.
func PrepareDemoData(ctx context.Context, path string) (err error) {
	// Circuit puts the path in a file: URI. Keep it a literal file name.
	if !filepath.IsAbs(path) || filepath.Clean(path) != path || strings.ContainsAny(path, "?#%") {
		return errors.New("SQLITE_PATH must be a clean absolute path without ?, # or %")
	}
	ctx, cancel := context.WithTimeout(ctx, 55*time.Second)
	defer cancel()

	// Two first starts can overlap. Lock the directory itself so a crash
	// releases the lock and leaves no lock file to clear on the next start.
	dir, err := os.Open(filepath.Dir(path))
	if err != nil {
		return err
	}
	defer dir.Close()
	for {
		err = syscall.Flock(int(dir.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
		if !errors.Is(err, syscall.EWOULDBLOCK) {
			break
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(25 * time.Millisecond):
		}
	}
	if err != nil {
		return err
	}
	if info, err := os.Lstat(path); err == nil {
		if !info.Mode().IsRegular() {
			return errors.New("SQLITE_PATH must point to a regular file")
		}
		return ErrDemoExists
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if err := checkSideFiles(path); err != nil {
		return err
	}

	stage := path + ".demo-new"
	if err := clearDemoStage(stage); err != nil {
		return err
	}
	defer func() { err = errors.Join(err, clearDemoStage(stage)) }()
	if err := buildDemoData(ctx, stage, time.Now()); err != nil {
		return err
	}
	if err := checkSideFiles(stage); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	// Publish atomically without replacing even a concurrent creator's file.
	return os.Link(stage, path)
}

func checkSideFiles(path string) error {
	for _, suffix := range []string{"-wal", "-shm", "-journal"} {
		if _, err := os.Lstat(path + suffix); err == nil {
			return errors.New("unexpected SQLite side file for " + path)
		} else if !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	return nil
}

func clearDemoStage(stage string) error {
	for _, suffix := range []string{"-wal", "-shm", "-journal", ""} {
		name := stage + suffix
		info, err := os.Lstat(name)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() {
			return errors.New("unexpected demonstration staging file " + name)
		}
		if err := os.Remove(name); err != nil {
			return err
		}
	}
	return nil
}

// The event belongs to the club in Melbourne, even if the host runs in UTC.
// On Saturday the next complete weekend starts seven calendar days later.
func nextSaturday(now time.Time) (string, error) {
	zone, err := wallclock.Zone("Australia/Melbourne")
	if err != nil {
		return "", err
	}
	local := now.In(zone)
	days := int(time.Saturday - local.Weekday())
	if days == 0 {
		days = 7
	}
	return local.AddDate(0, 0, days).Format(time.DateOnly), nil
}

func buildDemoData(ctx context.Context, path string, now time.Time) (err error) {
	s, err := Open(ctx, path)
	if err != nil {
		return fmt.Errorf("open migrated demo database: %w", err)
	}
	defer func() {
		if closeErr := s.Close(); closeErr != nil {
			err = errors.Join(err, fmt.Errorf("close demo database: %w", closeErr))
		}
	}()
	if _, _, err := s.Prepare(ctx, nil); err != nil {
		return fmt.Errorf("prepare demo database helpers: %w", err)
	}
	var seed [16]byte
	if _, err := rand.Read(seed[:]); err != nil {
		return fmt.Errorf("generate demo reset marker: %w", err)
	}
	generation := hex.EncodeToString(seed[:])
	first, err := nextSaturday(now)
	if err != nil {
		return fmt.Errorf("get Melbourne sailing dates: %w", err)
	}
	if _, err := s.db.ExecContext(ctx, `CREATE TABLE demo_generation (
		id INTEGER PRIMARY KEY CHECK (id = 1),
		value TEXT NOT NULL,
		first_saturday TEXT NOT NULL
	)`); err != nil {
		return fmt.Errorf("create demo generation table: %w", err)
	}
	if _, err := s.db.ExecContext(ctx, `INSERT INTO demo_generation (id, value, first_saturday) VALUES (1, ?, ?)`, generation, first); err != nil {
		return fmt.Errorf("record demo generation: %w", err)
	}

	demo, err := s.ForDemo(ctx)
	if err != nil {
		return fmt.Errorf("verify demo generation: %w", err)
	}
	if demo.DemoGeneration() != generation {
		return errors.New("demo generation does not match the generated value")
	}
	var count int
	if err := s.db.QueryRowContext(ctx, `SELECT count(*) FROM bookings`).Scan(&count); err != nil {
		return fmt.Errorf("verify saved plan count: %w", err)
	}
	if count != 0 {
		return fmt.Errorf("demo database has %d saved plans, want 0", count)
	}
	return sqlitex.Check(ctx, s.db)
}
