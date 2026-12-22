package store

import (
	"context"
	"encoding/json"
	"time"
)

type Settings struct {
	HomeFenPerKWh   *int64          `json:"homeFenPerKWh"`
	PublicFenPerKWh *int64          `json:"publicFenPerKWh"`
	Rules           map[string]bool `json:"rules"`
	QuietStart      string          `json:"quietStart"`
	QuietEnd        string          `json:"quietEnd"`
}

func RuleIDs() []string {
	return []string{"charge_complete", "tire_pressure", "unsecured", "software_update", "parking_drain", "authorization", "weekly_summary"}
}

func normalizeRules(rules map[string]bool) (map[string]bool, error) {
	all := make(map[string]bool)
	for _, id := range RuleIDs() {
		all[id] = rules[id]
	}
	for id := range rules {
		if _, ok := all[id]; !ok {
			return nil, ErrInvalid
		}
	}
	return all, nil
}

func validMoney(value *int64) bool { return value == nil || *value >= 0 }

func encodePreferences(rules map[string]bool, start, end string) (string, error) {
	for _, clock := range []string{start, end} {
		t, err := time.Parse("15:04", clock)
		if err != nil || t.Format("15:04") != clock {
			return "", ErrInvalid
		}
	}
	all, err := normalizeRules(rules)
	if err != nil {
		return "", err
	}
	data, err := json.Marshal(all)
	return string(data), err
}

func (s *Store) Settings(ctx context.Context) (Settings, error) {
	var v Settings
	var raw string
	err := s.db.QueryRowContext(ctx, "SELECT home_rate,public_rate,rules,quiet_start,quiet_end FROM settings WHERE id=1").Scan(&v.HomeFenPerKWh, &v.PublicFenPerKWh, &raw, &v.QuietStart, &v.QuietEnd)
	if err != nil {
		return Settings{}, err
	}
	if err = json.Unmarshal([]byte(raw), &v.Rules); err != nil {
		return Settings{}, err
	}
	v.Rules, err = normalizeRules(v.Rules)
	return v, err
}

func (s *Store) SaveSettings(ctx context.Context, v Settings) error {
	if !validMoney(v.HomeFenPerKWh) || !validMoney(v.PublicFenPerKWh) {
		return ErrInvalid
	}
	raw, err := encodePreferences(v.Rules, v.QuietStart, v.QuietEnd)
	if err != nil {
		return err
	}
	_, err = s.db.ExecContext(ctx, "UPDATE settings SET home_rate=?,public_rate=?,rules=?,quiet_start=?,quiet_end=? WHERE id=1", v.HomeFenPerKWh, v.PublicFenPerKWh, raw, v.QuietStart, v.QuietEnd)
	return err
}

func (s *Store) SetPayment(ctx context.Context, id string, paidFen *int64) error {
	if !validMoney(paidFen) {
		return ErrInvalid
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(ctx, "UPDATE records SET paid_fen=? WHERE id=? AND kind='charge'", paidFen, id)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrNotFound
	}
	// Explicit zero and clearing an old receipt are both owner edits. A
	// later telemetry re-projection must preserve either decision.
	if _, err = tx.ExecContext(ctx, "UPDATE telemetry_activities SET payment_edited=1 WHERE id=? AND kind='charge'", id); err != nil {
		return err
	}
	return tx.Commit()
}
