package main

import (
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/Leonmakes/tesla-site/internal/store"
	"github.com/Leonmakes/tesla-site/internal/telemetry"
)

const (
	siteAddr       = "127.0.0.1:18080"
	ownerIssuer    = "https://offline.example.com"
	ownerSubject   = "drill-owner"
	vehicleID      = "demo-paper-car"
	copies         = 625
	copiesPerBatch = 25
)

func secret() []byte {
	b := make([]byte, 32)
	rand.Read(b)
	return b
}

// Only seed a brand-new database inside an empty workspace. No OAuth request,
// refresh grant, external endpoint, or production bypass is involved.
func prepare(work, fixtures string) error {
	info, err := os.Lstat(work)
	if err != nil || !info.IsDir() {
		return errors.New("prepare requires an empty work directory")
	}
	contents, err := os.ReadDir(work)
	if err != nil || len(contents) != 0 {
		return errors.New("prepare requires an empty work directory")
	}
	if err = os.Chmod(work, 0700); err != nil {
		return err
	}

	key := secret()
	cookie := base64.RawURLEncoding.EncodeToString(secret())
	config := fmt.Sprintf("LISTEN_ADDR=%s\nSITE_ORIGIN=%s\nTESLA_OWNER_ISSUER=%s\nTESLA_OWNER_SUB=%s\nTESLA_VEHICLE_ID=%s\nTESLA_CLIENT_ID=local-drill\nTESLA_CLIENT_SECRET=%s\nTOKEN_ENCRYPTION_KEY=%s\nSESSION_SECRET=%s\n",
		siteAddr, ownerIssuer, ownerIssuer, ownerSubject, vehicleID, base64.RawURLEncoding.EncodeToString(secret()), base64.StdEncoding.EncodeToString(key), base64.StdEncoding.EncodeToString(secret()))
	if err = os.WriteFile(filepath.Join(work, ".env"), []byte(config), 0600); err != nil {
		return err
	}
	if err = os.WriteFile(filepath.Join(work, "session"), []byte(cookie), 0600); err != nil {
		return err
	}
	path := filepath.Join(work, "db", "records.sqlite")
	st, err := store.Open(path, key, store.Binding{Issuer: ownerIssuer, Subject: ownerSubject, Vehicle: vehicleID})
	if err != nil {
		return err
	}
	if err = st.Close(); err != nil {
		return err
	}
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return err
	}
	defer db.Close()
	digest := sha256.Sum256([]byte(cookie))
	if _, err = db.Exec("INSERT INTO sessions(digest,expires) VALUES(?,?)", digest[:], time.Now().Add(24*time.Hour).Unix()); err != nil {
		return err
	}
	return generateBurst(filepath.Join(work, "burst"), filepath.Join(fixtures, "01-day.json"))
}

func generateBurst(dir, source string) error {
	b, err := os.ReadFile(source)
	if err != nil {
		return err
	}
	var template []telemetry.Event
	if err = json.Unmarshal(b, &template); err != nil {
		return err
	}
	if len(template) != 8 {
		return errors.New("expected the eight events of 01-day.json")
	}
	if err = os.Mkdir(dir, 0700); err != nil {
		return err
	}

	// Preserve event order, independent meter increments, and reception lag.
	// Compress the sample day into a half-hour slot so no activities overlap.
	first := template[0].At
	firstSlot := time.Date(2027, 2, 1, 0, 0, 0, 0, time.FixedZone("UTC+08", 8*60*60))
	for i := 0; i < copies; i += copiesPerBatch {
		batch := make([]telemetry.Event, 0, len(template)*copiesPerBatch)
		for j := i; j < i+copiesPerBatch; j++ {
			prefix := fmt.Sprintf("burst-%03d-", j)
			slot := firstSlot.Add(time.Duration(j) * 30 * time.Minute)
			for _, e := range template {
				e.ID = prefix + e.ID
				e.ActivityID = prefix + e.ActivityID
				e.At = slot.Add(e.At.Sub(first) / 64)
				e.ReceivedAt = slot.Add(e.ReceivedAt.Sub(first) / 64)
				batch = append(batch, e)
			}
		}
		data, err := json.Marshal(batch)
		if err != nil {
			return err
		}
		name := fmt.Sprintf("%02d.json", i/copiesPerBatch+1)
		if err = os.WriteFile(filepath.Join(dir, name), data, 0600); err != nil {
			return err
		}
	}
	return nil
}
