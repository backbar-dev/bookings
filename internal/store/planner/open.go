// Package planner opens the local trial independently of the notes example.
package planner

import (
	"context"
	"embed"
	"errors"
	"io/fs"
	"path/filepath"

	"github.com/uppertoe/vps-app-kit/manifest"
	"github.com/uppertoe/vps-app-kit/ownership"
	"github.com/uppertoe/vps-app-kit/sqlitex"
	"github.com/uppertoe/vps-app-kit/teamstore"
)

//go:embed app.yaml migrations/*.sql
var files embed.FS

type Store struct {
	policy  *ownership.Policy
	teams   *teamstore.Store
	closeDB func() error
}

func Open(ctx context.Context, dir string) (*Store, error) {
	b, err := files.ReadFile("app.yaml")
	if err != nil {
		return nil, err
	}
	m, err := manifest.Parse(b)
	if err != nil {
		return nil, err
	}
	migrations, err := fs.Sub(files, "migrations")
	if err != nil {
		return nil, err
	}
	db, err := sqlitex.Open(filepath.Join(dir, "app.db"))
	if err != nil {
		return nil, err
	}
	teams, err := teamstore.New(teamstore.Options{DataDir: dir, Migrations: migrations})
	if err != nil {
		db.Close()
		return nil, err
	}
	policy, err := ownership.NewWithStore(ctx, db, teams, m)
	if err != nil {
		teams.Close()
		db.Close()
		return nil, err
	}
	return &Store{policy, teams, db.Close}, nil
}
func (s *Store) Close() error { return errors.Join(s.teams.Close(), s.closeDB()) }
