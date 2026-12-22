// Package site serves immutable demo files and authenticated owner routes.
package site

import (
	"bytes"
	"errors"
	"io/fs"
	"net/url"
	"os"
	"strings"

	"github.com/Leonmakes/tesla-site/internal/auth"
	"github.com/Leonmakes/tesla-site/internal/storeenv"
)

// Open does not contact the identity provider. An incomplete allowlist or
// developer app leaves the database closed and exposes only the public demo.
func Open(get func(string) string) (*Server, error) {
	root, err := os.OpenRoot(storeenv.DemoDir(get))
	if err != nil {
		return nil, errors.New("build the demo before starting the site")
	}
	s := &Server{demo: root.FS(), publicRoot: root}
	if _, err := fs.Stat(s.demo, "index.html"); err != nil {
		s.Close()
		return nil, errors.New("missing the demo index")
	}
	if err := s.configureOwner(get); err != nil {
		s.Close()
		return nil, err
	}
	return s, nil
}

func (s *Server) configureOwner(get func(string) string) error {
	cfg := auth.ChinaConfig()
	b := storeenv.Binding(get)
	cfg.Issuer = b.Issuer
	cfg.Subject = b.Subject
	cfg.ClientID = get("TESLA_CLIENT_ID")
	cfg.ClientSecret = get("TESLA_CLIENT_SECRET")
	if cfg.Issuer == "" || cfg.Subject == "" || b.Vehicle == "" || cfg.ClientID == "" || cfg.ClientSecret == "" {
		return nil
	}
	origin := strings.TrimSuffix(get("SITE_ORIGIN"), "/")
	u, err := url.Parse(origin)
	if err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil || u.Path != "" || u.RawQuery != "" || u.Fragment != "" || u.ForceQuery {
		return errors.New("SITE_ORIGIN requires an HTTPS origin")
	}
	cfg.RedirectURL = origin + "/auth/callback"
	s.provider, err = auth.New(cfg, nil)
	if err != nil {
		return err
	}
	key, err := storeenv.Key(get("TOKEN_ENCRYPTION_KEY"))
	if err != nil {
		return err
	}
	s.csrfKey, err = storeenv.Key(get("SESSION_SECRET"))
	if err != nil {
		return err
	}
	if bytes.Equal(key, s.csrfKey) {
		return errors.New("use separate site and encryption keys")
	}
	s.origin = origin
	s.db, err = storeenv.Open(get, key, b)
	return err
}

func (s *Server) Close() error {
	var err error
	if s.publicRoot != nil {
		err = s.publicRoot.Close()
	}
	if s.db != nil {
		err = errors.Join(err, s.db.Close())
	}
	return err
}
