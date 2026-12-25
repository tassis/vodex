// Package profile manages factory and user-defined analysis rules.
package profile

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"

	"yt-marker/assets/locale"
	"yt-marker/internal/domain"
	"yt-marker/internal/prompt"
	"yt-marker/internal/store/db"
)

type Manager struct {
	db      *sql.DB
	queries *db.Queries
}

func New(conn *sql.DB) *Manager { return &Manager{db: conn, queries: db.New(conn)} }

// The executable owns the factory settings. Only its selection as default
// changes at runtime. Job snapshots never read back from this template.
func Factory() (domain.Profile, error) {
	p := Standard()
	p.Builtin, p.Full = true, true
	rules, err := prompt.DefaultRules()
	if err != nil {
		return domain.Profile{}, err
	}
	p.Rules = rules
	for i := range p.Rules {
		r := &p.Rules[i]
		r.Before, r.After, r.Enabled = p.Before, p.After, p.Commands
	}
	return p, p.Validate()
}

func (s *Manager) Seed() error {
	p, err := Factory()
	if err != nil {
		return err
	}
	data, err := json.Marshal(p)
	if err != nil {
		return err
	}
	return s.queries.SeedProfile(context.Background(), string(data))
}

func Standard() domain.Profile {
	return domain.Profile{Name: locale.Profile.DefaultName, Default: true, Commands: true, Highlights: true, Chapters: true, Before: 3, After: 2, Detail: locale.Profile.Standard, Threshold: locale.Profile.Standard}
}

func saveProfile(tx *sql.Tx, p domain.Profile) (int64, error) {
	p.Builtin = false // Never accept a built-in flag from the client.
	if e := p.Validate(); e != nil {
		return 0, e
	}
	b, _ := json.Marshal(p)
	if p.Default {
		if _, e := tx.Exec("UPDATE analysis_profiles SET chosen=0"); e != nil {
			return 0, e
		}
	}
	if p.ID == 0 {
		res, e := tx.Exec("INSERT INTO analysis_profiles(data,chosen) VALUES(?,?)", string(b), p.Default)
		if e != nil {
			return 0, e
		}
		return res.LastInsertId()
	}
	res, e := tx.Exec("UPDATE analysis_profiles SET data=?,revision=revision+1,chosen=max(chosen,?) WHERE id=? AND revision=? AND builtin=0", string(b), p.Default, p.ID, p.Revision)
	if e != nil {
		return 0, e
	}
	if n, _ := res.RowsAffected(); n != 1 {
		return 0, errors.New(locale.Profile.ReadOnly)
	}
	return p.ID, nil
}

func (s *Manager) Profiles(ctx context.Context) ([]domain.Profile, error) {
	rows, e := s.db.QueryContext(ctx, "SELECT id,revision,chosen,builtin,data FROM analysis_profiles ORDER BY chosen DESC,builtin DESC,id")
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	items := []domain.Profile{}
	for rows.Next() {
		var p domain.Profile
		var raw []byte
		var id int64
		var rev int
		var chosen, builtin bool
		if e = rows.Scan(&id, &rev, &chosen, &builtin, &raw); e != nil {
			return nil, e
		}
		if e = json.Unmarshal(raw, &p); e != nil {
			return nil, e
		}
		p.ID, p.Revision, p.Default = id, rev, chosen
		p.Builtin = builtin
		items = append(items, p)
	}
	return items, rows.Err()
}

func (s *Manager) DeleteProfile(ctx context.Context, id int64) (bool, error) {
	res, e := s.db.ExecContext(ctx, "DELETE FROM analysis_profiles WHERE id=? AND chosen=0 AND builtin=0", id)
	if e != nil {
		return false, e
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return false, errors.New(locale.Profile.CannotDelete)
	}
	return true, nil
}

func (s *Manager) SaveProfile(ctx context.Context, p domain.Profile) (int64, error) {
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return 0, e
	}
	defer tx.Rollback()
	id, e := saveProfile(tx, p)
	if e != nil {
		return 0, e
	}
	return id, tx.Commit()
}

// Switching defaults must never write the profile contents.
func (s *Manager) ChooseProfile(ctx context.Context, id int64) (int64, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	if _, err = tx.Exec("UPDATE analysis_profiles SET chosen=0 WHERE chosen=1"); err != nil {
		return 0, err
	}
	res, err := tx.Exec("UPDATE analysis_profiles SET chosen=1 WHERE id=?", id)
	if err != nil {
		return 0, err
	}
	if n, _ := res.RowsAffected(); n != 1 {
		return 0, errors.New(locale.Profile.Missing)
	}
	return id, tx.Commit()
}
