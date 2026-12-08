package db

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/InfamousQ/brick_layout_manager/internal/domain"
)

// Errors for module changes. A module the caller may not see is ErrNotFound
// (rule 49); ErrAdminHidden is for its owner, who sees it as a locked entry
// but can't change it (rule 46).
var (
	ErrConflict    = errors.New("module changed elsewhere")
	ErrAdminHidden = errors.New("module hidden by an admin")
	ErrEmptyModule = errors.New("module has no plates")
)

// nextUpdatedAt makes sure every change gives the module a new updated_at,
// even two changes in the same microsecond: the editor's conflict check
// depends on it (rule 59).
const nextUpdatedAt = `greatest(now(), m.updated_at + interval '1 microsecond')`

// MyModules lists one member's modules for My modules (US-2.1): q searches
// names, sort is "changed" (default), "name" or "created", and visibility
// filters ("" = all). Admin-hidden modules are included; the API turns them
// into locked stubs (rule 46).
func (s *Store) MyModules(ctx context.Context, ownerID, q, sort, visibility string) ([]Module, error) {
	order := `m.updated_at DESC`
	switch sort {
	case "name":
		order = `lower(m.name), m.updated_at DESC`
	case "created":
		order = `m.created_at DESC`
	}
	rows, err := s.pool.Query(ctx, `
		SELECT `+moduleColumns+`
		FROM modules m JOIN users u ON u.id = m.owner_id
		WHERE m.owner_id = $1
		  AND ($2 = '' OR m.name ILIKE $3)
		  AND ($4 = '' OR m.visibility = $4)
		ORDER BY `+order+`, m.id
		LIMIT 1000`, ownerID, q, likePattern(q), visibility)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := []Module{}
	for rows.Next() {
		m, err := scanModule(rows)
		if err != nil {
			return nil, err
		}
		list = append(list, m)
	}
	return list, rows.Err()
}

// CreateModule adds a new, empty, Hidden module (rules 44, US-2.2).
func (s *Store) CreateModule(ctx context.Context, id, ownerID, name string, width, height int) (Module, error) {
	var m Module
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `
			INSERT INTO modules (id, owner_id, name, width, height) VALUES ($1, $2, $3, $4, $5)`,
			id, ownerID, name, width, height); err != nil {
			return err
		}
		if err := logModule(ctx, tx, ownerID, "created", id, name, ""); err != nil {
			return err
		}
		var err error
		m, err = moduleTx(ctx, tx, id)
		return err
	})
	return m, err
}

// ModuleSave is the whole module as the editor's autosave sends it (tech/03).
// BaseUpdatedAt is the updated_at the editor's copy started from.
type ModuleSave struct {
	Name, Description, ProjectURL string
	Width, Height                 int
	Plates                        []Plate
	BaseStuds                     bool
	BaseUpdatedAt                 time.Time
}

// SaveModule replaces a module's content. It is refused with ErrConflict when
// the module changed since BaseUpdatedAt (rule 59). Removing the last
// plate of a public module makes it Hidden (rule 64); madeHidden says so.
// Edits are logged at most once per 15 minutes per module (rule 67).
func (s *Store) SaveModule(ctx context.Context, userID, id string, in ModuleSave) (m Module, madeHidden bool, err error) {
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		cur, err := ownModuleForUpdate(ctx, tx, userID, id)
		if err != nil {
			return err
		}
		if !cur.updatedAt.Equal(in.BaseUpdatedAt) {
			return ErrConflict
		}
		visibility := cur.visibility
		if visibility == "public" && len(in.Plates) == 0 {
			visibility, madeHidden = "hidden", true
		}
		plates, err := json.Marshal(in.Plates)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `
			UPDATE modules m SET name = $2, width = $3, height = $4, description = $5, project_url = $6,
			       plates = $7, base_studs = $8, visibility = $9, updated_at = `+nextUpdatedAt+`
			WHERE m.id = $1`,
			id, in.Name, in.Width, in.Height, in.Description, in.ProjectURL, plates, in.BaseStuds, visibility); err != nil {
			return err
		}
		if in.Name != cur.name {
			if err := logModule(ctx, tx, userID, "renamed", id, in.Name, "Was “"+cur.name+"”"); err != nil {
				return err
			}
		}
		if madeHidden {
			if err := logModule(ctx, tx, userID, "hidden", id, in.Name, "The last plate was deleted"); err != nil {
				return err
			}
		}
		// At most one "edited" entry per module per 15 minutes (rule 67).
		if _, err := tx.Exec(ctx, `
			INSERT INTO activity_log (actor_id, action, module_id, module_name)
			SELECT $1, 'edited', $2, $3
			WHERE NOT EXISTS (SELECT 1 FROM activity_log
			                  WHERE module_id = $2 AND action = 'edited' AND at > now() - interval '15 minutes')`,
			userID, id, in.Name); err != nil {
			return err
		}
		m, err = moduleTx(ctx, tx, id)
		return err
	})
	return m, madeHidden, err
}

// SetVisibility switches the owner's module between public and hidden
// (rule 45). An empty module can't be made public (rule 64). It doesn't
// change updated_at: publishing isn't an edit of the design, and an editor
// open meanwhile keeps saving without a conflict.
func (s *Store) SetVisibility(ctx context.Context, userID, id, visibility string) (Module, error) {
	var m Module
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		cur, err := ownModuleForUpdate(ctx, tx, userID, id)
		if err != nil {
			return err
		}
		if visibility == "public" && cur.plateCount == 0 {
			return ErrEmptyModule
		}
		if visibility != cur.visibility {
			if _, err := tx.Exec(ctx, `UPDATE modules SET visibility = $2 WHERE id = $1`, id, visibility); err != nil {
				return err
			}
			action := map[string]string{"public": "published", "hidden": "hidden"}[visibility]
			if err := logModule(ctx, tx, userID, action, id, cur.name, ""); err != nil {
				return err
			}
		}
		m, err = moduleTx(ctx, tx, id)
		return err
	})
	return m, err
}

// SetModuleCopies records how many copies the owner has (rule 94). Like a
// visibility change it isn't an edit: "last changed" stays.
func (s *Store) SetModuleCopies(ctx context.Context, userID, id string, copies int) (Module, error) {
	var m Module
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if _, err := ownModuleForUpdate(ctx, tx, userID, id); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE modules SET copies = $2 WHERE id = $1`, id, copies); err != nil {
			return err
		}
		var err error
		m, err = moduleTx(ctx, tx, id)
		return err
	})
	return m, err
}

// RenameModule changes only the name, from My modules (US-2.5). It is an
// edit: an editor open elsewhere gets a conflict on its next save.
func (s *Store) RenameModule(ctx context.Context, userID, id, name string) (Module, error) {
	var m Module
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		cur, err := ownModuleForUpdate(ctx, tx, userID, id)
		if err != nil {
			return err
		}
		if name != cur.name {
			if _, err := tx.Exec(ctx, `UPDATE modules m SET name = $2, updated_at = `+nextUpdatedAt+` WHERE m.id = $1`, id, name); err != nil {
				return err
			}
			if err := logModule(ctx, tx, userID, "renamed", id, name, "Was “"+cur.name+"”"); err != nil {
				return err
			}
		}
		m, err = moduleTx(ctx, tx, id)
		return err
	})
	return m, err
}

// DuplicateModule copies the owner's module as "<name> (copy)" in the
// owner's language, Hidden (rule 44, US-2.5).
func (s *Store) DuplicateModule(ctx context.Context, userID, lang, id, newID string) (Module, error) {
	var m Module
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		cur, err := ownModuleForUpdate(ctx, tx, userID, id)
		if err != nil {
			return err
		}
		name := domain.CopyName(cur.name, lang)
		if _, err := tx.Exec(ctx, `
			INSERT INTO modules (id, owner_id, name, width, height, visibility, description, project_url, plates, base_studs)
			SELECT $2, owner_id, $3, width, height, 'hidden', description, project_url, plates, base_studs
			FROM modules WHERE id = $1`, id, newID, name); err != nil {
			return err
		}
		if err := logModule(ctx, tx, userID, "duplicated", newID, name, "Copy of “"+cur.name+"”"); err != nil {
			return err
		}
		m, err = moduleTx(ctx, tx, newID)
		return err
	})
	return m, err
}

// DeleteModule deletes the owner's module permanently, whatever its
// visibility (rules 30, 46, 47). Layouts that place it keep a placeholder
// with its name and size (rule 91).
func (s *Store) DeleteModule(ctx context.Context, userID, id string) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		var name string
		var width, height int
		err := tx.QueryRow(ctx, `DELETE FROM modules WHERE id = $1 AND owner_id = $2 RETURNING name, width, height`,
			id, userID).Scan(&name, &width, &height)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if err := keepLastKnown(ctx, tx, "module", id, name, width, height); err != nil {
			return err
		}
		return logModule(ctx, tx, userID, "deleted", id, name, "")
	})
}

// HistoryEntry is one activity log entry about a module (US-2.7).
type HistoryEntry struct {
	At        time.Time
	ActorID   string // "" once the account is deleted (rule 68)
	ActorName string
	Action    string
	Details   string
}

// ModuleHistory returns a module's activity log, newest first.
func (s *Store) ModuleHistory(ctx context.Context, moduleID string) ([]HistoryEntry, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT a.at, coalesce(u.id, ''), coalesce(u.display_name, 'Deleted member'), a.action, a.details
		FROM activity_log a LEFT JOIN users u ON u.id = a.actor_id
		WHERE a.module_id = $1
		ORDER BY a.at DESC, a.id DESC
		LIMIT 200`, moduleID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := []HistoryEntry{}
	for rows.Next() {
		var e HistoryEntry
		if err := rows.Scan(&e.At, &e.ActorID, &e.ActorName, &e.Action, &e.Details); err != nil {
			return nil, err
		}
		list = append(list, e)
	}
	return list, rows.Err()
}

// --- helpers -------------------------------------------------------------------

type lockedModule struct {
	name, visibility string
	updatedAt        time.Time
	plateCount       int
}

// ownModuleForUpdate locks the user's own module for a change. Someone else's
// module is ErrNotFound; an admin-hidden one is ErrAdminHidden (rule 46).
func ownModuleForUpdate(ctx context.Context, tx pgx.Tx, userID, id string) (lockedModule, error) {
	var l lockedModule
	var owner string
	err := tx.QueryRow(ctx, `
		SELECT owner_id, name, visibility, updated_at, jsonb_array_length(plates)
		FROM modules WHERE id = $1 FOR UPDATE`, id,
	).Scan(&owner, &l.name, &l.visibility, &l.updatedAt, &l.plateCount)
	switch {
	case errors.Is(err, pgx.ErrNoRows) || (err == nil && owner != userID):
		return l, ErrNotFound
	case err != nil:
		return l, err
	case l.visibility == "admin-hidden":
		return l, ErrAdminHidden
	}
	return l, nil
}

func moduleTx(ctx context.Context, tx pgx.Tx, id string) (Module, error) {
	return scanModule(tx.QueryRow(ctx, `
		SELECT `+moduleColumns+` FROM modules m JOIN users u ON u.id = m.owner_id WHERE m.id = $1`, id))
}

func logModule(ctx context.Context, tx pgx.Tx, actorID, action, moduleID, moduleName, details string) error {
	_, err := tx.Exec(ctx, `
		INSERT INTO activity_log (actor_id, action, module_id, module_name, details) VALUES ($1, $2, $3, $4, $5)`,
		actorID, action, moduleID, moduleName, details)
	return err
}
