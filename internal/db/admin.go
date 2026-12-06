package db

import (
	"context"
	"errors"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
)

// ErrLastAdmin: the change would leave no active admin (rule 41).
var ErrLastAdmin = errors.New("the last active admin can't do this")

// ErrNotAdmin: the actor is no longer an active admin (lost the role or was
// blocked while the request was on its way).
var ErrNotAdmin = errors.New("not an active admin")

// adminLock serialises the rules about admins: "the first account becomes
// admin" (CreateUser) and "the last active admin stays" (rule 41), so two
// simultaneous requests can't break them (tech/01).
const adminLock = 727275

// --- Settings ------------------------------------------------------------------

// Settings are the app-wide switches admins change in the admin panel.
type Settings struct {
	// SignUpOpen: visitors may create accounts (rule 18). When off, sign-up is
	// still allowed while the installation has no accounts, so the first
	// account (the admin, rule 28) can always be made.
	SignUpOpen bool
}

const signUpOpenKey = "sign_up_open"

// Settings returns the stored settings; missing rows mean the defaults.
func (s *Store) Settings(ctx context.Context) (Settings, error) {
	var open bool
	err := s.pool.QueryRow(ctx,
		`SELECT coalesce((SELECT value FROM app_meta WHERE key = $1), 'on') = 'on'`, signUpOpenKey).Scan(&open)
	return Settings{SignUpOpen: open}, err
}

// SignUpAllowed is what sign-up checks: open, or no accounts yet.
func (s *Store) SignUpAllowed(ctx context.Context) (bool, error) {
	var ok bool
	err := s.pool.QueryRow(ctx, `
		SELECT coalesce((SELECT value FROM app_meta WHERE key = $1), 'on') = 'on'
		       OR NOT EXISTS (SELECT 1 FROM users)`, signUpOpenKey).Scan(&ok)
	return ok, err
}

// SetSignUpOpen opens or closes sign-up and logs who did it (rule 66).
// Setting the value it already has changes and logs nothing.
func (s *Store) SetSignUpOpen(ctx context.Context, actorID string, open bool) error {
	value, details := "off", "Sign-up closed"
	if open {
		value, details = "on", "Sign-up opened"
	}
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		// Serialised with other admin changes, so two admins can't both log a change.
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock($1)`, adminLock); err != nil {
			return err
		}
		var current string
		if err := tx.QueryRow(ctx, `SELECT coalesce((SELECT value FROM app_meta WHERE key = $1), 'on')`,
			signUpOpenKey).Scan(&current); err != nil {
			return err
		}
		if current == value {
			return nil
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO app_meta (key, value) VALUES ($1, $2)
			ON CONFLICT (key) DO UPDATE SET value = excluded.value, updated_at = now()`,
			signUpOpenKey, value); err != nil {
			return err
		}
		return logAccount(ctx, tx, actorID, "setting-changed", "", details)
	})
}

// --- Members (admin) -------------------------------------------------------------

// AdminUser is a member as admins see them: with email and status (tech/03).
type AdminUser struct {
	User
	Modules int
}

// AdminUsers lists members, newest first. q searches display names and
// emails (US-5.1).
func (s *Store) AdminUsers(ctx context.Context, q string, limit, offset int) ([]AdminUser, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT `+userColumns+`, (SELECT count(*) FROM modules m WHERE m.owner_id = u.id)
		FROM users u
		WHERE $1 = '' OR u.display_name ILIKE $2 OR u.email ILIKE $2
		ORDER BY u.created_at DESC, u.id
		LIMIT $3 OFFSET $4`, q, likePattern(q), limit, offset)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := []AdminUser{}
	for rows.Next() {
		var a AdminUser
		if a.User, err = scanUser(rows, &a.Modules); err != nil {
			return nil, err
		}
		list = append(list, a)
	}
	return list, rows.Err()
}

func adminUserTx(ctx context.Context, tx pgx.Tx, id string) (AdminUser, error) {
	var a AdminUser
	var err error
	a.User, err = scanUser(tx.QueryRow(ctx, `
		SELECT `+userColumns+`, (SELECT count(*) FROM modules m WHERE m.owner_id = u.id)
		FROM users u WHERE u.id = $1`, id), &a.Modules)
	return a, err
}

// UserChange is what an admin changes about a member; nil fields stay.
type UserChange struct {
	Status *string  // "active" or "blocked"
	Roles  []string // the full new set; nil = unchanged
}

// ChangeUser applies an admin's change to a member (US-5.2, US-5.3) and logs
// each part of it (rule 66). The last active admin can't remove their own
// admin role or block themselves (rule 41): ErrLastAdmin. Roles must already
// be valid (domain.NormalizeRoles). It also returns the member's status
// before the change, so the caller knows whether this change blocked them.
func (s *Store) ChangeUser(ctx context.Context, actorID, targetID string, c UserChange) (out AdminUser, statusBefore string, err error) {
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock($1)`, adminLock); err != nil {
			return err
		}
		// Checked again under the lock: the actor may have lost the role
		// since the request started.
		var isAdmin bool
		if err := tx.QueryRow(ctx, `
			SELECT EXISTS (SELECT 1 FROM users WHERE id = $1 AND status = 'active' AND 'admin' = ANY (roles))`,
			actorID).Scan(&isAdmin); err != nil {
			return err
		}
		if !isAdmin {
			return ErrNotAdmin
		}
		before, err := adminUserTx(ctx, tx, targetID)
		if err != nil {
			return err
		}
		statusBefore = before.Status
		status, roles := before.Status, before.Roles
		if c.Status != nil {
			status = *c.Status
		}
		if c.Roles != nil {
			roles = c.Roles
		}
		stillAdmin := status == "active" && slices.Contains(roles, "admin")
		if before.Status == "active" && before.HasRole("admin") && !stillAdmin {
			var others int
			if err := tx.QueryRow(ctx, `
				SELECT count(*) FROM users
				WHERE status = 'active' AND 'admin' = ANY (roles) AND id <> $1`, targetID).Scan(&others); err != nil {
				return err
			}
			if others == 0 {
				return ErrLastAdmin
			}
		}

		if _, err := tx.Exec(ctx, `UPDATE users SET status = $2, roles = $3 WHERE id = $1`, targetID, status, roles); err != nil {
			return err
		}
		if status != before.Status {
			action := map[string]string{"blocked": "user-blocked", "active": "user-unblocked"}[status]
			if err := logAccount(ctx, tx, actorID, action, targetID, ""); err != nil {
				return err
			}
		}
		for _, r := range roles {
			if !before.HasRole(r) {
				if err := logAccount(ctx, tx, actorID, "role-given", targetID, r); err != nil {
					return err
				}
			}
		}
		for _, r := range before.Roles {
			if !slices.Contains(roles, r) {
				if err := logAccount(ctx, tx, actorID, "role-removed", targetID, r); err != nil {
					return err
				}
			}
		}
		out, err = adminUserTx(ctx, tx, targetID)
		return err
	})
	return out, statusBefore, err
}

// logAccount adds an account or admin entry to the activity log (rule 66).
func logAccount(ctx context.Context, tx pgx.Tx, actorID, action, subjectID, details string) error {
	_, err := tx.Exec(ctx, `
		INSERT INTO activity_log (actor_id, action, subject_user_id, details) VALUES ($1, $2, nullif($3, ''), $4)`,
		actorID, action, subjectID, details)
	return err
}

// --- Rate limits (tech/01) -------------------------------------------------------

// HitRateLimit counts one more attempt for key in the window starting at
// start and returns the count including it.
func (s *Store) HitRateLimit(ctx context.Context, key string, start time.Time) (int, error) {
	var hits int
	err := s.pool.QueryRow(ctx, `
		INSERT INTO rate_limits (key, window_start, hits) VALUES ($1, $2, 1)
		ON CONFLICT (key, window_start) DO UPDATE SET hits = rate_limits.hits + 1
		RETURNING hits`, key, start).Scan(&hits)
	return hits, err
}

// UnhitRateLimit takes one attempt back off a counter, in the window it was
// counted in.
func (s *Store) UnhitRateLimit(ctx context.Context, key string, start time.Time) error {
	_, err := s.pool.Exec(ctx, `
		UPDATE rate_limits SET hits = hits - 1 WHERE key = $1 AND window_start = $2 AND hits > 0`, key, start)
	return err
}

// DeleteOldRateLimits removes windows that started before the given time.
func (s *Store) DeleteOldRateLimits(ctx context.Context, before time.Time) (int64, error) {
	tag, err := s.pool.Exec(ctx, `DELETE FROM rate_limits WHERE window_start < $1`, before)
	return tag.RowsAffected(), err
}
