// Package storeenv shares the bound private database configuration between the
// website and the offline receiver. Opening a database requires no network.
package storeenv

import (
	"encoding/base64"
	"errors"
	"os"
	"path/filepath"

	"github.com/Leonmakes/tesla-site/internal/store"
)

func DemoDir(get func(string) string) string {
	if dir := get("DEMO_DIR"); dir != "" {
		return dir
	}
	return "dist/demo"
}

func Binding(get func(string) string) store.Binding {
	return store.Binding{Issuer: get("TESLA_OWNER_ISSUER"), Subject: get("TESLA_OWNER_SUB"), Vehicle: get("TESLA_VEHICLE_ID")}
}

func Open(get func(string) string, key []byte, b store.Binding) (*store.Store, error) {
	path := get("PRIVATE_DB_PATH")
	if path == "" {
		return nil, errors.New("PRIVATE_DB_PATH is required")
	}
	pub, err := resolvedPath(DemoDir(get))
	if err != nil {
		return nil, errors.New("invalid public directory")
	}
	path, err = resolvedPath(path)
	if err != nil {
		return nil, errors.New("invalid private database path")
	}
	if rel, err := filepath.Rel(pub, path); err == nil && filepath.IsLocal(rel) {
		return nil, errors.New("private database must be outside the demo directory")
	}

	db, err := store.Open(path, key, b)
	if err != nil {
		return nil, errors.New("could not open the bound private database")
	}
	return db, nil
}

// Resolve existing links even if the DB or its parent will be created.
func resolvedPath(path string) (string, error) {
	absolute, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	prefix := absolute
	for {
		_, err := os.Lstat(prefix)
		if err == nil {
			break
		}
		if !errors.Is(err, os.ErrNotExist) || prefix == filepath.Dir(prefix) {
			return "", err
		}
		prefix = filepath.Dir(prefix)
	}
	real, err := filepath.EvalSymlinks(prefix)
	if err != nil {
		return "", err
	}
	suffix, err := filepath.Rel(prefix, absolute)
	if err != nil {
		return "", err
	}
	return filepath.Join(real, suffix), nil
}

func Key(value string) ([]byte, error) {
	key, err := base64.StdEncoding.DecodeString(value)
	if err != nil || len(key) != 32 {
		return nil, errors.New("site keys must each contain 32 base64-encoded bytes")
	}
	return key, nil
}
