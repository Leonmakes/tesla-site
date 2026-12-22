package main

import (
	"context"
	"crypto/rand"
	"database/sql"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"testing"

	"github.com/Leonmakes/tesla-site/internal/store"
)

func database(t *testing.T, dir string) (string, *sql.DB) {
	t.Helper()
	path := filepath.Join(dir, "车辆 private.sqlite")
	key := make([]byte, 32)
	if _, err := rand.Read(key); err != nil {
		t.Fatal(err)
	}
	s, err := store.Open(path, key, store.Binding{Issuer: "https://example.com", Subject: "fixture-owner", Vehicle: "paper"})
	if err != nil {
		t.Fatal(err)
	}
	if err = s.Close(); err != nil {
		t.Fatal(err)
	}
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	t.Cleanup(func() { db.Close() })
	for _, query := range []string{"PRAGMA wal_autocheckpoint=0", "CREATE TABLE receipt_test (id INTEGER PRIMARY KEY)", "INSERT INTO receipt_test VALUES(1)"} {
		if _, err := db.Exec(query); err != nil {
			t.Fatal(err)
		}
	}
	return path, db
}

func TestOnlineSnapshotAndRestore(t *testing.T) {
	dir := t.TempDir()
	source, db := database(t, dir)
	if st, err := os.Stat(source + "-wal"); err != nil || st.Size() == 0 {
		t.Fatal("live database must have a nonempty WAL")
	}
	tx, err := db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	if _, err := tx.Exec("INSERT INTO receipt_test VALUES(2)"); err != nil {
		t.Fatal(err)
	}
	backup := filepath.Join(dir, "snapshot #1.sqlite")
	if err := snapshot(t.Context(), source, backup); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	restore := filepath.Join(dir, "restored.sqlite")
	if err := snapshot(t.Context(), backup, restore); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{backup, restore} {
		db, err := readOnly(path)
		if err != nil {
			t.Fatal(err)
		}
		var n int
		err = db.QueryRow("SELECT COUNT(*) FROM receipt_test").Scan(&n)
		db.Close()
		if err != nil || n != 1 {
			t.Fatalf("snapshot count %d, error %v", n, err)
		}
		info, err := os.Stat(path)
		if err != nil || (runtime.GOOS != "windows" && info.Mode().Perm() != 0600) {
			t.Fatal("snapshot must have owner-only permissions")
		}
	}
}

func TestOnlyOnePublisherAndNoOverwrite(t *testing.T) {
	dir := t.TempDir()
	source, _ := database(t, dir)
	dest := filepath.Join(dir, "copy.sqlite")
	var group sync.WaitGroup
	results := make(chan error, 3)
	for i := 0; i < cap(results); i++ {
		group.Add(1)
		go func() {
			defer group.Done()
			results <- snapshot(context.Background(), source, dest)
		}()
	}
	group.Wait()
	close(results)
	success := 0
	for err := range results {
		if err == nil {
			success++
		}
	}
	if success != 1 {
		t.Fatalf("successful publishers: %d", success)
	}
	if err := snapshot(t.Context(), source, source); err == nil {
		t.Fatal("overwrote source")
	}
	target := filepath.Join(dir, "orphan.sqlite")
	if err := os.WriteFile(target+"-wal", []byte("keep"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := snapshot(t.Context(), source, target); err == nil {
		t.Fatal("accepted a target with an existing WAL")
	}
	if err := snapshot(t.Context(), target+"-wal", filepath.Join(dir, "bad.sqlite")); err == nil {
		t.Fatal("accepted corrupt input")
	}
	files, err := filepath.Glob(filepath.Join(dir, ".sqlite-snapshot-*"))
	if err != nil || len(files) != 0 {
		t.Fatalf("temporary snapshot or auxiliary files left behind: %v", files)
	}
}
