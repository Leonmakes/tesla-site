package main

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Leonmakes/tesla-site/internal/site"
	"github.com/Leonmakes/tesla-site/internal/store"
	"github.com/Leonmakes/tesla-site/internal/telemetry"
)

func TestDrillChecksWorkWithTheSiteAndAnIsolatedDatabase(t *testing.T) {
	work := t.TempDir()
	fixtures := filepath.Join("..", "..", "fixtures", "telemetry")
	if err := prepare(work, fixtures); err != nil {
		t.Fatal(err)
	}
	if err := prepare(work, fixtures); err == nil {
		t.Fatal("prepare reused existing files")
	}
	config, err := os.ReadFile(filepath.Join(work, ".env"))
	if err != nil {
		t.Fatal(err)
	}
	env := map[string]string{}
	for _, line := range strings.Fields(string(config)) {
		k, v, ok := strings.Cut(line, "=")
		if !ok {
			t.Fatal("invalid env")
		}
		env[k] = v
	}
	dbPath := filepath.Join(work, "db", "records.sqlite")
	t.Setenv("PRIVATE_DB_PATH", dbPath)
	env["PRIVATE_DB_PATH"] = dbPath
	demo := t.TempDir()
	env["DEMO_DIR"] = demo
	if err = os.WriteFile(filepath.Join(demo, "index.html"), []byte("示例数据"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(demo, "assets"), 0700); err != nil {
		t.Fatal(err)
	}
	bundle := `const DATA = {"months":{"2026-12":{"DistanceM":280000,"ChargedWh":54000,"KnownCostFen":4360,"WhPerKm":160.71428571428572}}};`
	if err := os.WriteFile(filepath.Join(demo, "assets", "data.js"), []byte(bundle), 0600); err != nil {
		t.Fatal(err)
	}
	if checkDemoLedger([]byte(strings.Replace(bundle, "4360", "4361", 1))) == nil {
		t.Fatal("incorrect demo cost accepted")
	}
	app, err := site.Open(func(k string) string { return env[k] })
	if err != nil {
		t.Fatal(err)
	}
	defer app.Close()
	server := httptest.NewServer(app)
	defer server.Close()
	old := client.Transport
	transport := &http.Transport{DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
		if addr != siteAddr {
			t.Fatalf("unexpected destination %s", addr)
		}
		return (&net.Dialer{}).DialContext(ctx, network, server.Listener.Addr().String())
	}}
	client.Transport = transport
	defer func() { client.Transport = old; transport.CloseIdleConnections() }()
	if err = probe(work); err != nil {
		t.Fatal(err)
	}
	key, err := base64.StdEncoding.DecodeString(env["TOKEN_ENCRYPTION_KEY"])
	if err != nil {
		t.Fatal(err)
	}
	st, err := store.Open(dbPath, key, store.Binding{Issuer: ownerIssuer, Subject: ownerSubject, Vehicle: vehicleID})
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	originals, err := filepath.Glob(filepath.Join(fixtures, "*.json"))
	if err != nil {
		t.Fatal(err)
	}
	burst, err := filepath.Glob(filepath.Join(work, "burst", "*.json"))
	if err != nil || len(burst) != 25 {
		t.Fatal("missing test batches")
	}
	for _, f := range append(originals, burst...) {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		var events []telemetry.Event
		if err = json.Unmarshal(b, &events); err != nil {
			t.Fatal(err)
		}
		if err = st.Ingest(t.Context(), events); err != nil {
			t.Fatal(err)
		}
	}
	if err = probe(work); err != nil {
		t.Fatal(err)
	}
	var first, again bytes.Buffer
	if err = snapshot(work, &first); err != nil {
		t.Fatal(err)
	}
	if err = snapshot(work, &again); err != nil {
		t.Fatal(err)
	}
	if first.String() != again.String() {
		t.Fatal("non-deterministic report")
	}
}
