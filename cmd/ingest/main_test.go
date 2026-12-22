package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/base64"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Leonmakes/tesla-site/internal/storeenv"
)

func TestReceiverFromFilesAndStdin(t *testing.T) {
	root := t.TempDir()
	key := make([]byte, 32)
	if _, err := rand.Read(key); err != nil {
		t.Fatal(err)
	}
	env := map[string]string{
		"PRIVATE_DB_PATH": filepath.Join(root, "private", "offline.sqlite"), "DEMO_DIR": filepath.Join(root, "public"),
		"TOKEN_ENCRYPTION_KEY": base64.StdEncoding.EncodeToString(key), "TESLA_OWNER_ISSUER": "https://example.com",
		"TESLA_OWNER_SUB": "offline-example", "TESLA_VEHICLE_ID": "demo-paper-car",
	}
	get := func(k string) string { return env[k] }
	ctx := context.Background()
	batch := filepath.Join("..", "..", "fixtures", "telemetry", "01-day.json")
	if err := run(ctx, get, []string{batch}, nil, io.Discard); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(batch)
	if err != nil {
		t.Fatal(err)
	}
	if err := run(ctx, get, nil, bytes.NewReader(data), io.Discard); err != nil {
		t.Fatal(err)
	}
	db, err := storeenv.Open(get, key, storeenv.Binding(get))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	for _, bad := range []string{"null", string(data) + " []", `[{"unknown_field":1}]`, strings.ReplaceAll(string(data), "demo-paper-car", "other-vehicle")} {
		if err := run(ctx, get, nil, strings.NewReader(bad), io.Discard); err == nil {
			t.Fatal("invalid batch accepted")
		}
	}
	records, err := db.Telemetry(ctx)
	if err != nil {
		t.Fatal(err)
	}
	m, err := records.Month(2026, time.December)
	if err != nil || m.TripCount != 1 || m.DistanceM != 6000 || m.DriveWh != 900 || m.ChargeCount != 1 || m.ChargedWh != 9000 || m.KnownCostFen() != 585 {
		t.Fatalf("saved ledger after replay and rejected inputs: %+v, %v", m, err)
	}
}
