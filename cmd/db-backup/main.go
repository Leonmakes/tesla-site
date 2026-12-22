// Command db-backup creates and restores consistent SQLite snapshots, including
// commits still in the source WAL. Both operations publish to a new file.
package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"

	_ "modernc.org/sqlite"
)

func main() {
	args := os.Args[1:]
	if len(args) != 3 || (args[0] != "backup" && args[0] != "restore") {
		fmt.Fprintln(os.Stderr, "usage: db-backup backup SOURCE_DB NEW_SNAPSHOT | db-backup restore SNAPSHOT NEW_DB")
		os.Exit(2)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := snapshot(ctx, args[1], args[2]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	fmt.Println("SQLite integrity_check: ok")
}

// readOnly uses a file, not a caller-supplied DSN. Do not use immutable=1 on
// a live database: that option makes SQLite ignore uncheckpointed WAL data.
func readOnly(path string) (*sql.DB, error) {
	path = filepath.ToSlash(path)
	if !strings.HasPrefix(path, "/") {
		path = "/" + path
	}
	u := url.URL{Scheme: "file", Path: path}
	q := url.Values{"mode": {"ro"}, "_pragma": {"busy_timeout(10000)"}}
	u.RawQuery = q.Encode()
	db, err := sql.Open("sqlite", u.String())
	if err == nil {
		db.SetMaxOpenConns(1)
	}
	return db, err
}

func newTarget(path string) error {
	for _, suffix := range []string{"", "-wal", "-shm", "-journal"} {
		_, err := os.Lstat(path + suffix)
		if err == nil {
			return errors.New("target database or its SQLite sidecar already exists")
		}
		if !errors.Is(err, os.ErrNotExist) {
			return errors.New("cannot inspect target directory")
		}
	}
	return nil
}

func snapshot(ctx context.Context, source, dest string) error {
	source, err := filepath.Abs(source)
	if err != nil {
		return errors.New("invalid database path")
	}
	dest, err = filepath.Abs(dest)
	if err != nil {
		return errors.New("invalid destination path")
	}
	if err := newTarget(dest); err != nil {
		return err
	}
	db, err := readOnly(source)
	if err != nil {
		return errors.New("cannot open the source database")
	}
	defer db.Close()

	dir := filepath.Dir(dest)
	tmp, err := os.CreateTemp(dir, ".sqlite-snapshot-*")
	if err != nil {
		return errors.New("cannot create snapshot in destination directory")
	}
	name := tmp.Name()
	defer os.Remove(name)
	if err := tmp.Close(); err != nil {
		return errors.New("cannot close new snapshot file")
	}
	// VACUUM INTO accepts an empty target and builds a consistent snapshot in
	// one SQLite read transaction without modifying or stopping the source.
	if _, err := db.ExecContext(ctx, "VACUUM INTO ?", name); err != nil {
		return errors.New("SQLite snapshot failed; check source accessibility, lock timeout and free space")
	}
	if err := verify(ctx, name); err != nil {
		return err
	}
	f, err := os.OpenFile(name, os.O_RDWR, 0)
	if err != nil {
		return errors.New("cannot reopen snapshot for sync")
	}
	err = f.Sync()
	closeErr := f.Close()
	if err != nil || closeErr != nil {
		return errors.New("cannot sync snapshot")
	}
	if err := newTarget(dest); err != nil {
		return err
	}
	// Link within the same directory publishes atomically and cannot replace
	// another process's winner, even when both started with an absent target.
	if err := os.Link(name, dest); err != nil {
		return errors.New("cannot publish snapshot; destination must support hard links and be unused")
	}
	if runtime.GOOS != "windows" {
		d, err := os.Open(dir)
		if err != nil {
			return errors.New("snapshot published but directory could not be opened for sync")
		}
		defer d.Close()
		if err := d.Sync(); err != nil {
			return errors.New("snapshot published but directory sync failed")
		}
	}
	return nil
}

func verify(ctx context.Context, path string) error {
	db, err := readOnly(path)
	if err != nil {
		return errors.New("cannot open copied database")
	}
	defer db.Close()
	var answer string
	if err := db.QueryRowContext(ctx, "PRAGMA integrity_check").Scan(&answer); err != nil || answer != "ok" {
		return errors.New("SQLite integrity check failed")
	}
	var owner int
	if err := db.QueryRowContext(ctx, "SELECT id FROM owner WHERE id=1 AND length(binding)=32 AND length(key_check)>0").Scan(&owner); err != nil || owner != 1 {
		return errors.New("snapshot does not contain a bound owner database")
	}
	return nil
}
