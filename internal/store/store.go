// Package store owns the single owner's private SQLite database. Public pages do
// not need to import it or open a database.
package store

import (
	"bytes"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"errors"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	_ "modernc.org/sqlite"
)

var (
	ErrInvalid     = errors.New("invalid private record or setting")
	ErrNotFound    = errors.New("private record not found")
	ErrReauthorize = errors.New("owner authorization required")
	ErrBinding     = errors.New("private database belongs to another binding or encryption key")
)

const SessionLifetime = 30 * 24 * time.Hour

type Binding struct{ Issuer, Subject, Vehicle string }

type Store struct {
	db        *sql.DB
	aead      cipher.AEAD
	binding   []byte
	vehicleID string
}

const schema = `
CREATE TABLE IF NOT EXISTS owner (
	id INTEGER PRIMARY KEY CHECK (id = 1),
	binding BLOB NOT NULL,
	key_check BLOB NOT NULL,
	authorization TEXT NOT NULL DEFAULT 'unconfigured',
	refresh BLOB,
	refresh_at INTEGER,
	push TEXT NOT NULL DEFAULT 'unknown'
);
CREATE TABLE IF NOT EXISTS sessions (
	digest BLOB PRIMARY KEY NOT NULL,
	expires INTEGER NOT NULL
);
CREATE INDEX IF NOT EXISTS session_expiry ON sessions(expires);
CREATE TABLE IF NOT EXISTS settings (
	id INTEGER PRIMARY KEY CHECK (id=1),
	home_rate INTEGER,
	public_rate INTEGER,
	rules TEXT NOT NULL DEFAULT '{}',
	quiet_start TEXT NOT NULL DEFAULT '23:00',
	quiet_end TEXT NOT NULL DEFAULT '07:00'
);
INSERT OR IGNORE INTO settings(id) VALUES(1);
CREATE TABLE IF NOT EXISTS records (
	id TEXT PRIMARY KEY NOT NULL,
	kind TEXT NOT NULL CHECK(kind IN ('trip','charge')),
	place TEXT NOT NULL,
	start_ms INTEGER NOT NULL,
	end_ms INTEGER NOT NULL,
	distance_m INTEGER NOT NULL,
	energy_wh INTEGER NOT NULL,
	paid_fen INTEGER
);
CREATE INDEX IF NOT EXISTS record_timeline ON records(start_ms DESC, id);

CREATE TABLE IF NOT EXISTS telemetry_events (
	id TEXT PRIMARY KEY NOT NULL,
	activity_id TEXT NOT NULL,
	event_at TEXT NOT NULL,
	received_at TEXT NOT NULL,
	payload BLOB NOT NULL
);
CREATE INDEX IF NOT EXISTS activity_events ON telemetry_events(activity_id, event_at, id);
CREATE TABLE IF NOT EXISTS telemetry_activities (
	id TEXT PRIMARY KEY NOT NULL,
	kind TEXT NOT NULL CHECK(kind IN ('trip','charge','parking')),
	first_at TEXT NOT NULL,
	timeline BLOB NOT NULL,
	detail BLOB,
	payment_edited INTEGER NOT NULL DEFAULT 0
);
`

// Open verifies the preconfigured binding even when reopening a database. Keys
// must be 32 decoded bytes. The database contains no raw session cookies.
func Open(path string, key []byte, b Binding) (*Store, error) {
	if path == "" || len(key) != 32 || b.Issuer == "" || b.Subject == "" || b.Vehicle == "" {
		return nil, ErrInvalid
	}
	absolute, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	if err = os.MkdirAll(filepath.Dir(absolute), 0700); err != nil {
		return nil, err
	}
	f, err := os.OpenFile(absolute, os.O_RDWR|os.O_CREATE, 0600)
	if err != nil {
		return nil, err
	}
	if err = f.Close(); err != nil {
		return nil, err
	}
	name := filepath.ToSlash(absolute)
	if !strings.HasPrefix(name, "/") {
		name = "/" + name
	}
	u := url.URL{Scheme: "file", Path: name}
	q := u.Query()
	q.Add("_pragma", "busy_timeout(10000)")
	q.Add("_pragma", "journal_mode(WAL)")
	q.Set("_txlock", "immediate")
	u.RawQuery = q.Encode()
	db, err := sql.Open("sqlite", u.String())
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(4)
	block, err := aes.NewCipher(key)
	if err != nil {
		db.Close()
		return nil, err
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		db.Close()
		return nil, err
	}
	encoded, _ := json.Marshal([]string{b.Issuer, b.Subject, b.Vehicle})
	digest := sha256.Sum256(encoded)
	s := &Store{db: db, aead: aead, binding: digest[:], vehicleID: b.Vehicle}
	if err = s.initialize(); err != nil {
		db.Close()
		return nil, err
	}
	return s, nil
}

func (s *Store) initialize() error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err = tx.Exec(schema); err != nil {
		return err
	}
	var binding, proof []byte
	err = tx.QueryRow("SELECT binding,key_check FROM owner WHERE id=1").Scan(&binding, &proof)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		proof, err = s.seal("key-check", []byte("ready"))
		if err != nil {
			return err
		}
		_, err = tx.Exec("INSERT INTO owner (id,binding,key_check) VALUES(1,?,?)", s.binding, proof)
		if err != nil {
			return err
		}
	case err != nil:
		return err
	default:
		plain, err := s.open("key-check", proof)
		if !bytes.Equal(binding, s.binding) || err != nil || string(plain) != "ready" {
			return ErrBinding
		}
	}
	return tx.Commit()
}

func (s *Store) Close() error { return s.db.Close() }

func (s *Store) aad(purpose string) []byte {
	return append([]byte("tesla-site/v1/"+purpose+"/"), s.binding...)
}

func (s *Store) seal(purpose string, plain []byte) ([]byte, error) {
	nonce := make([]byte, s.aead.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return nil, err
	}
	return s.aead.Seal(nonce, nonce, plain, s.aad(purpose)), nil
}
func (s *Store) open(purpose string, sealed []byte) ([]byte, error) {
	n := s.aead.NonceSize()
	if len(sealed) < n+s.aead.Overhead() {
		return nil, ErrBinding
	}
	return s.aead.Open(nil, sealed[:n], sealed[n:], s.aad(purpose))
}

// Login persists the verified grant and new browser session atomically.
func (s *Store) Login(ctx context.Context, session, refresh string, accessExpiry, now time.Time) error {
	if session == "" || refresh == "" || !accessExpiry.After(now) {
		return ErrInvalid
	}
	sealed, err := s.seal("refresh", []byte(refresh))
	if err != nil {
		return err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err = tx.ExecContext(ctx, "DELETE FROM sessions WHERE expires<=?", now.Unix()); err != nil {
		return err
	}
	digest := sha256.Sum256([]byte(session))
	if _, err = tx.ExecContext(ctx, "INSERT INTO sessions(digest,expires) VALUES(?,?)", digest[:], now.Add(SessionLifetime).Unix()); err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, "UPDATE owner SET refresh=?,refresh_at=?,authorization='valid' WHERE id=1", sealed, accessExpiry.Unix()); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) Session(ctx context.Context, session string, now time.Time) (bool, error) {
	if session == "" {
		return false, nil
	}
	digest := sha256.Sum256([]byte(session))
	var valid bool
	err := s.db.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM sessions WHERE digest=? AND expires>?)", digest[:], now.Unix()).Scan(&valid)
	return valid, err
}

func (s *Store) Logout(ctx context.Context, session string) error {
	digest := sha256.Sum256([]byte(session))
	_, err := s.db.ExecContext(ctx, "DELETE FROM sessions WHERE digest=?", digest[:])
	return err
}

type Status struct {
	Authorization string `json:"authorization"`
	Push          string `json:"push"`
}

func (s *Store) Status(ctx context.Context) (Status, error) {
	var st Status
	err := s.db.QueryRowContext(ctx, "SELECT authorization,push FROM owner WHERE id=1").Scan(&st.Authorization, &st.Push)
	return st, err
}

// RefreshDue reserves the SQLite writer before reading the single-use token.
// Concurrent callers, including other processes, recheck the schedule after the
// first writer commits. Once the provider returns a rotated token, stopping the
// worker must not cancel the transaction which saves it.
func (s *Store) RefreshDue(ctx context.Context, now time.Time, exchange func(context.Context, string) (string, time.Time, error)) error {
	conn, err := s.db.Conn(ctx)
	if err != nil {
		return err
	}
	defer conn.Close()
	// The database lock waits at most 10s and the provider HTTP client at
	// most 12s. Reserve additional time for the local write and commit.
	writeCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), time.Minute)
	defer cancel()
	tx, err := conn.BeginTx(writeCtx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var sealed []byte
	err = tx.QueryRowContext(ctx, "SELECT refresh FROM owner WHERE id=1 AND authorization='valid' AND refresh_at<=?", now.Unix()).Scan(&sealed)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	plain, err := s.open("refresh", sealed)
	if err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	next, expires, err := exchange(ctx, string(plain))
	if errors.Is(err, ErrReauthorize) {
		if _, err = tx.ExecContext(writeCtx, "UPDATE owner SET authorization='reauthorize', refresh=NULL, refresh_at=NULL WHERE id=1"); err != nil {
			return err
		}
		if err = tx.Commit(); err != nil {
			return err
		}
		return ErrReauthorize
	}
	if err != nil {
		return errors.New("private authorization refresh temporarily unavailable")
	}
	if next == "" || !expires.After(now) {
		return errors.New("invalid authorization refresh response")
	}
	sealed, err = s.seal("refresh", []byte(next))
	if err != nil {
		return err
	}
	if _, err = tx.ExecContext(writeCtx, "UPDATE owner SET refresh=?, refresh_at=? WHERE id=1", sealed, expires.Unix()); err != nil {
		return err
	}
	return tx.Commit()
}
