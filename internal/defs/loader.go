package defs

import (
	"context"

	"logsheet/internal/engine"
	"logsheet/internal/platform/db"
)

// Loader gives other packages (entries) read access to definitions.
type Loader struct{ svc *Service }

func NewLoader(s *Service) *Loader { return &Loader{svc: s} }

// LoadedVersion is a version's schema plus what is needed to fill it.
type LoadedVersion struct {
	VersionID  int64
	Rev        int
	Status     string
	LogsheetID int64
	Forms      []FormDef
	Schema     engine.Schema
	Refs       []string // master refs used by lookups
}

// Load returns one version, ready for the engine.
func (l *Loader) Load(ctx context.Context, versionID int64) (LoadedVersion, error) {
	v, err := l.svc.repo.version(ctx, l.svc.pool, versionID)
	if db.IsNoRows(err) {
		return LoadedVersion{}, errVersionNotFound
	}
	if err != nil {
		return LoadedVersion{}, err
	}
	forms, err := l.svc.repo.forms(ctx, l.svc.pool, versionID)
	if err != nil {
		return LoadedVersion{}, err
	}
	return LoadedVersion{
		VersionID: v.ID, Rev: v.Rev, Status: v.Status, LogsheetID: v.LogsheetID,
		Forms: forms, Schema: Schema(forms), Refs: lookupRefs(forms),
	}, nil
}
