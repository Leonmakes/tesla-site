package store

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

var owner = Binding{Issuer: "https://id.example.com", Subject: "test-subject", Vehicle: "test-vehicle"}

func newKey(t *testing.T) []byte {
	t.Helper()
	key := make([]byte, 32)
	if _, err := rand.Read(key); err != nil {
		t.Fatal(err)
	}
	return key
}

func marker(t *testing.T) string { return base64.RawURLEncoding.EncodeToString(newKey(t)) }

func openDB(t *testing.T, path string, key []byte) *Store {
	t.Helper()
	s, err := Open(path, key, owner)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := s.Close(); err != nil {
			t.Error(err)
		}
	})
	return s
}

func newDB(t *testing.T) (*Store, string, []byte) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "private.sqlite")
	key := newKey(t)
	return openDB(t, path, key), path, key
}

func checkSession(t *testing.T, s *Store, session string, at time.Time, want bool) {
	t.Helper()
	got, err := s.Session(t.Context(), session, at)
	if err != nil || got != want {
		t.Fatalf("session valid=%v, want %v; err %v", got, want, err)
	}
}

func checkStatus(t *testing.T, s *Store, authorization string) {
	t.Helper()
	got, err := s.Status(t.Context())
	if err != nil || got.Authorization != authorization || got.Push != "unknown" {
		t.Fatalf("status = %+v, err %v", got, err)
	}
}

func TestBindingAndSessionLifetime(t *testing.T) {
	s, path, key := newDB(t)
	ctx := t.Context()
	now := time.Now().UTC().Truncate(time.Second)
	checkStatus(t, s, "unconfigured")
	session, refresh := marker(t), marker(t)
	if err := s.Login(ctx, session, refresh, now.Add(time.Hour), now); err != nil {
		t.Fatal(err)
	}
	checkStatus(t, s, "valid")
	checkSession(t, s, marker(t), now, false)
	checkSession(t, s, session, now.Add(SessionLifetime-time.Second), true)
	checkSession(t, s, session, now.Add(SessionLifetime), false)
	reopened := openDB(t, path, key)
	checkSession(t, reopened, session, now, true)
	for _, b := range []Binding{{owner.Issuer + "x", owner.Subject, owner.Vehicle}, {owner.Issuer, owner.Subject + "x", owner.Vehicle}, {owner.Issuer, owner.Subject, owner.Vehicle + "x"}} {
		if other, err := Open(path, key, b); !errors.Is(err, ErrBinding) {
			if other != nil {
				other.Close()
			}
			t.Fatalf("changed binding accepted or wrong error: %v", err)
		}
	}
	if other, err := Open(path, newKey(t), owner); !errors.Is(err, ErrBinding) {
		if other != nil {
			other.Close()
		}
		t.Fatalf("changed key accepted or wrong error: %v", err)
	}
	if err := reopened.Logout(ctx, session); err != nil {
		t.Fatal(err)
	}
	checkSession(t, s, session, now, false)
	checkStatus(t, s, "valid")
}

func readSealed(t *testing.T, s *Store) []byte {
	t.Helper()
	var b []byte
	if err := s.db.QueryRow("SELECT refresh FROM owner").Scan(&b); err != nil {
		t.Fatal(err)
	}
	return b
}

func TestEncryptedAtRestAndRandomNonces(t *testing.T) {
	s, path, _ := newDB(t)
	now := time.Now().UTC()
	refresh := marker(t)
	session := marker(t)
	if err := s.Login(t.Context(), session, refresh, now.Add(time.Hour), now); err != nil {
		t.Fatal(err)
	}
	first := readSealed(t, s)
	if err := s.Login(t.Context(), marker(t), refresh, now.Add(time.Hour), now); err != nil {
		t.Fatal(err)
	}
	second := readSealed(t, s)
	n := s.aead.NonceSize()
	if len(first) <= n || len(second) <= n || bytes.Equal(first[:n], second[:n]) {
		t.Fatal("nonce not unique")
	}
	if _, err := s.open("key-check", second); err == nil {
		t.Fatal("ciphertext accepted for another purpose")
	}
	second[len(second)-1] ^= 1
	if _, err := s.open("refresh", second); err == nil {
		t.Fatal("altered ciphertext accepted")
	}
	digest := sha256.Sum256([]byte(session))
	var count int
	if err := s.db.QueryRow("SELECT COUNT(*) FROM sessions WHERE digest=?", digest[:]).Scan(&count); err != nil || count != 1 {
		t.Fatalf("cookie digest count %d, err %v", count, err)
	}
	for _, name := range []string{path, path + "-wal"} {
		content, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		if len(content) == 0 {
			t.Fatal("empty file", filepath.Ext(name))
		}
		if bytes.Contains(content, []byte(session)) || bytes.Contains(content, []byte(refresh)) {
			t.Fatal("plaintext found on disk")
		}
	}
}

func TestConcurrentRefreshAndRevocation(t *testing.T) {
	s, path, key := newDB(t)
	second := openDB(t, path, key)
	ctx := t.Context()
	now := time.Now().UTC().Truncate(time.Second)
	session, old, rotated := marker(t), marker(t), marker(t)
	due := now.Add(time.Minute)
	if err := s.Login(ctx, session, old, due, now); err != nil {
		t.Fatal(err)
	}
	if err := s.AddRecord(ctx, Record{ID: "entry", Kind: "trip", Place: "test-place", Start: now, End: due}); err != nil {
		t.Fatal(err)
	}
	var exchanges atomic.Int32
	nextExpiry := due.Add(time.Hour)
	entered, release := make(chan struct{}), make(chan struct{})
	exchange := func(ctx context.Context, rt string) (string, time.Time, error) {
		if exchanges.Add(1) == 1 {
			close(entered)
		}
		if rt != old {
			return "", time.Time{}, errors.New("stale refresh token")
		}
		<-release
		return rotated, nextExpiry, nil
	}
	one, two := make(chan error, 1), make(chan error, 1)
	go func() { one <- s.RefreshDue(ctx, due, exchange) }()
	select {
	case <-entered:
	case err := <-one:
		t.Fatalf("first refresh did not enter exchange: %v", err)
	case <-time.After(5 * time.Second):
		t.Fatal("first refresh did not reach exchange")
	}
	go func() { two <- second.RefreshDue(ctx, due, exchange) }()
	close(release)
	if err := <-one; err != nil {
		t.Fatal(err)
	}
	if err := <-two; err != nil {
		t.Fatal(err)
	}
	if exchanges.Load() != 1 {
		t.Fatal("duplicate concurrent exchange")
	}
	var revoked atomic.Int32
	exchangeRevoked := func(_ context.Context, rt string) (string, time.Time, error) {
		if rt != rotated {
			return "", time.Time{}, errors.New("old refresh token was reused")
		}
		revoked.Add(1)
		return "", time.Time{}, ErrReauthorize
	}
	go func() { one <- s.RefreshDue(ctx, nextExpiry, exchangeRevoked) }()
	go func() { two <- second.RefreshDue(ctx, nextExpiry, exchangeRevoked) }()
	err1, err2 := <-one, <-two
	if revoked.Load() != 1 || !((errors.Is(err1, ErrReauthorize) && err2 == nil) || (err1 == nil && errors.Is(err2, ErrReauthorize))) {
		t.Fatalf("revocation results %v %v, exchanges %d", err1, err2, revoked.Load())
	}
	if len(readSealed(t, s)) != 0 {
		t.Fatal("revoked refresh retained")
	}
	checkStatus(t, second, "reauthorize")
	checkSession(t, second, session, nextExpiry, true)
	history, err := second.History(ctx)
	if err != nil || len(history) != 1 || history[0].ID != "entry" {
		t.Fatalf("history after revocation: %v %v", history, err)
	}
}

func TestRefreshPersistsReplyAfterCancellation(t *testing.T) {
	for _, outcome := range []string{"rotated", "revoked"} {
		t.Run(outcome, func(t *testing.T) {
			s, _, _ := newDB(t)
			now := time.Now().UTC().Truncate(time.Second)
			due := now.Add(time.Hour)
			old, next, session := marker(t), marker(t), marker(t)
			if err := s.Login(t.Context(), session, old, due, now); err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			err := s.RefreshDue(ctx, due, func(context.Context, string) (string, time.Time, error) {
				// The provider has consumed the old single-use token. A shutdown
				// now should still persist its definitive reply.
				cancel()
				if outcome == "revoked" {
					return "", time.Time{}, ErrReauthorize
				}
				return next, due.Add(time.Hour), nil
			})
			sealed := readSealed(t, s)
			if outcome == "revoked" {
				if !errors.Is(err, ErrReauthorize) || len(sealed) != 0 {
					t.Fatalf("lost revocation after worker cancellation: %v", err)
				}
				checkStatus(t, s, "reauthorize")
			} else {
				if err != nil {
					t.Fatal(err)
				}
				actual, err := s.open("refresh", sealed)
				if err != nil || string(actual) != next {
					t.Fatal("lost rotation after worker cancellation")
				}
				checkStatus(t, s, "valid")
			}
			checkSession(t, s, session, due, true)
		})
	}
}

func TestFailureRollsBackSessionAndGrant(t *testing.T) {
	s, _, _ := newDB(t)
	ctx := t.Context()
	now := time.Now().UTC().Truncate(time.Second)
	old, newToken := marker(t), marker(t)
	expires := now.Add(time.Hour)
	if err := s.Login(ctx, marker(t), old, expires, now); err != nil {
		t.Fatal(err)
	}
	before := readSealed(t, s)
	_, err := s.db.Exec("CREATE TRIGGER simulate_disk_error BEFORE UPDATE OF refresh ON owner BEGIN SELECT RAISE(ABORT,'failed to persist grant'); END")
	if err != nil {
		t.Fatal(err)
	}
	session := marker(t)
	if err = s.Login(ctx, session, newToken, expires, now); err == nil {
		t.Fatal("login succeeded after failed grant write")
	}
	checkSession(t, s, session, now, false)
	if err = s.RefreshDue(ctx, expires, func(_ context.Context, r string) (string, time.Time, error) {
		return newToken, expires.Add(time.Hour), nil
	}); err == nil {
		t.Fatal("rotation succeeded after failed write")
	}
	if !bytes.Equal(before, readSealed(t, s)) {
		t.Fatal("failed update changed stored ciphertext")
	}
	err = s.RefreshDue(ctx, expires, func(_ context.Context, r string) (string, time.Time, error) {
		return "", time.Time{}, errors.New("upstream echoed " + r)
	})
	if err == nil || strings.Contains(err.Error(), old) {
		t.Fatal("transient failure leaked token or returned success")
	}
	checkStatus(t, s, "valid")
	if !bytes.Equal(before, readSealed(t, s)) {
		t.Fatal("temporary failure changed stored ciphertext")
	}
}
