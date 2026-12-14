package db

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/alexedwards/scs/pgxstore"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/InfamousQ/brick_layout_manager/internal/domain"
)

var (
	ErrNotFound         = errors.New("not found")
	ErrEmailTaken       = errors.New("email already in use")
	ErrDisplayNameTaken = errors.New("display name already in use")
)

// Store holds every SQL statement the application runs (tech/01: no SQL
// anywhere else).
type Store struct {
	pool *pgxpool.Pool
}

func NewStore(pool *pgxpool.Pool) *Store { return &Store{pool: pool} }

func (s *Store) Ping(ctx context.Context) error { return s.pool.Ping(ctx) }

// --- Users -------------------------------------------------------------------

type User struct {
	ID             string
	Email          string
	DisplayName    string
	PasswordHash   string // "" when the user has none (later: social sign-in only)
	Bio            string
	WebsiteURL     string
	Roles          []string
	Status         string
	EmailConfirmed bool
	Language       string // interface language, "en", "fi" or "sv"; "" if not chosen yet (rule 84)
	CommentOrder   string // "oldest" or "latest" first (rule 103)
	CreatedAt      time.Time
}

func (u User) HasRole(role string) bool {
	for _, r := range u.Roles {
		if r == role {
			return true
		}
	}
	return false
}

const userColumns = `u.id, u.email, u.display_name, coalesce(u.password_hash, ''), u.bio, u.website_url,
	u.roles, u.status, u.email_confirmed, coalesce(u.language, ''), u.comment_order, u.created_at`

func scanUser(row pgx.Row, extra ...any) (User, error) {
	var u User
	dest := append([]any{&u.ID, &u.Email, &u.DisplayName, &u.PasswordHash, &u.Bio, &u.WebsiteURL,
		&u.Roles, &u.Status, &u.EmailConfirmed, &u.Language, &u.CommentOrder, &u.CreatedAt}, extra...)
	err := row.Scan(dest...)
	if errors.Is(err, pgx.ErrNoRows) {
		return u, ErrNotFound
	}
	return u, err
}

// uniqueViolation turns the unique constraints on users into domain errors.
func uniqueViolation(err error) error {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		switch pgErr.ConstraintName {
		case "users_email_unique":
			return ErrEmailTaken
		case "users_display_name_unique":
			return ErrDisplayNameTaken
		}
	}
	return err
}

type NewUser struct {
	ID, Email, DisplayName, PasswordHash string
	Status                               string // "" = active
	EmailConfirmed                       bool
	Language                             string // "" = not chosen yet (demo accounts)
}

// CreateUser inserts a member and logs the sign-up (rule 66). The first
// account on a new installation also becomes admin (rule 28); a
// transaction-level lock makes that race-safe.
func (s *Store) CreateUser(ctx context.Context, n NewUser) (User, error) {
	if n.Status == "" {
		n.Status = "active"
	}
	var u User
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock($1)`, adminLock); err != nil {
			return err
		}
		var first bool
		if err := tx.QueryRow(ctx, `SELECT NOT EXISTS (SELECT 1 FROM users)`).Scan(&first); err != nil {
			return err
		}
		roles := []string{"member"}
		if first {
			roles = append(roles, "admin")
		}
		var err error
		u, err = scanUser(tx.QueryRow(ctx, `
			INSERT INTO users AS u (id, email, display_name, password_hash, roles, status, email_confirmed, language)
			VALUES ($1, $2, $3, $4, $5, $6, $7, nullif($8, ''))
			RETURNING `+userColumns,
			n.ID, n.Email, n.DisplayName, n.PasswordHash, roles, n.Status, n.EmailConfirmed, n.Language))
		if err != nil {
			return err
		}
		return logAccount(ctx, tx, u.ID, "signed-up", u.ID, "")
	})
	return u, uniqueViolation(err)
}

// ActiveUser returns a user who may use the app: missing and blocked users
// are ErrNotFound. Every signed-in request looks the user up this way, so
// blocking takes effect at once.
func (s *Store) ActiveUser(ctx context.Context, id string) (User, error) {
	return scanUser(s.pool.QueryRow(ctx, `SELECT `+userColumns+` FROM users u WHERE u.id = $1 AND u.status = 'active'`, id))
}

func (s *Store) UserByEmail(ctx context.Context, email string) (User, error) {
	return scanUser(s.pool.QueryRow(ctx, `SELECT `+userColumns+` FROM users u WHERE u.email = $1`, email))
}

func (s *Store) CountUsers(ctx context.Context) (int, error) {
	var n int
	err := s.pool.QueryRow(ctx, `SELECT count(*) FROM users`).Scan(&n)
	return n, err
}

func (s *Store) SetPasswordHash(ctx context.Context, userID, hash string) error {
	_, err := s.pool.Exec(ctx, `UPDATE users SET password_hash = $2 WHERE id = $1`, userID, hash)
	return err
}

// ProfileChange is what a member can change about their own account: their
// profile (rule 65), interface language (rule 84) and comment order (rule 103).
type ProfileChange struct {
	DisplayName, Bio, WebsiteURL, Language, CommentOrder string
}

// UpdateProfile saves a member's own profile and settings.
func (s *Store) UpdateProfile(ctx context.Context, userID string, c ProfileChange) (User, error) {
	u, err := scanUser(s.pool.QueryRow(ctx, `
		UPDATE users AS u SET display_name = $2, bio = $3, website_url = $4, language = nullif($5, ''), comment_order = $6
		WHERE u.id = $1
		RETURNING `+userColumns, userID, c.DisplayName, c.Bio, c.WebsiteURL, c.Language, c.CommentOrder))
	return u, uniqueViolation(err)
}

type Profile struct {
	ID, DisplayName, Bio, WebsiteURL string
	PublicModules, PublicLayouts     int
}

// Profile is a member's public page with the number of public modules and
// layouts it lists. Blocked members are "not found" (rules 65, 93).
func (s *Store) Profile(ctx context.Context, userID string) (Profile, error) {
	var p Profile
	err := s.pool.QueryRow(ctx, `
		SELECT u.id, u.display_name, u.bio, u.website_url,
		       (SELECT count(*) FROM modules m WHERE m.owner_id = u.id AND m.visibility = 'public'),
		       (SELECT count(*) FROM layouts l WHERE l.owner_id = u.id AND l.visibility = 'public'
		          AND EXISTS (SELECT 1 FROM layout_items li WHERE li.layout_id = l.id))
		FROM users u
		WHERE u.id = $1 AND u.status = 'active'`, userID,
	).Scan(&p.ID, &p.DisplayName, &p.Bio, &p.WebsiteURL, &p.PublicModules, &p.PublicLayouts)
	if errors.Is(err, pgx.ErrNoRows) {
		return p, ErrNotFound
	}
	return p, err
}

// --- Sessions (tech/01) ------------------------------------------------------

// SessionStore is where the scs library keeps sessions, in the "sessions"
// table (migration 0003). The SQL is the library's own. Its background
// clean-up is turned off (interval 0): the app runs no background work
// (implementation-option/02), so expired rows are deleted by
// DeleteExpiredSessions instead.
func (s *Store) SessionStore() *pgxstore.PostgresStore {
	return pgxstore.NewWithCleanupInterval(s.pool, 0)
}

// DeleteExpiredSessions removes sessions past their expiry. Expired sessions
// are refused anyway; this only keeps the table small.
func (s *Store) DeleteExpiredSessions(ctx context.Context) (int64, error) {
	tag, err := s.pool.Exec(ctx, `DELETE FROM sessions WHERE expiry < now()`)
	return tag.RowsAffected(), err
}

// --- Modules -------------------------------------------------------------------

// Plate is stored as JSON inside the module, in drawing order (tech/01).
type Plate = domain.Plate

type Module struct {
	ID, Name                string
	Width, Height           int
	Visibility              string
	Description, ProjectURL string
	Plates                  []Plate
	BaseStuds               bool // the uncovered area has studs (rule 83)
	Copies                  int  // how many the owner has (rule 94)
	CommentsOn              bool // members may comment (rule 96)
	OwnerID, OwnerName      string
	OwnerStatus             string
	CreatedAt, UpdatedAt    time.Time
}

const moduleColumns = `m.id, m.name, m.width, m.height, m.visibility, m.description, m.project_url,
	m.plates, m.base_studs, m.copies, m.comments_on, u.id, u.display_name, u.status, m.created_at, m.updated_at`

func scanModule(row pgx.Row) (Module, error) {
	var m Module
	var plates []byte
	err := row.Scan(&m.ID, &m.Name, &m.Width, &m.Height, &m.Visibility, &m.Description, &m.ProjectURL,
		&plates, &m.BaseStuds, &m.Copies, &m.CommentsOn, &m.OwnerID, &m.OwnerName, &m.OwnerStatus, &m.CreatedAt, &m.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return m, ErrNotFound
	}
	if err != nil {
		return m, err
	}
	return m, json.Unmarshal(plates, &m.Plates)
}

func (s *Store) Module(ctx context.Context, id string) (Module, error) {
	return scanModule(s.pool.QueryRow(ctx, `
		SELECT `+moduleColumns+` FROM modules m JOIN users u ON u.id = m.owner_id WHERE m.id = $1`, id))
}

// likePattern escapes LIKE wildcards so a search for "50%" means just that.
func likePattern(q string) string {
	r := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)
	return "%" + r.Replace(q) + "%"
}

// Gallery lists public, non-empty modules of active members, most recently
// changed first (rules 51, 57–58, 64). q searches module names and owners'
// display names; ownerID limits it to one member (profile pages).
func (s *Store) Gallery(ctx context.Context, q, ownerID string, limit, offset int) ([]Module, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT `+moduleColumns+`
		FROM modules m JOIN users u ON u.id = m.owner_id
		WHERE m.visibility = 'public' AND u.status = 'active'
		  AND jsonb_array_length(m.plates) > 0
		  AND ($1 = '' OR m.name ILIKE $2 OR u.display_name ILIKE $2)
		  AND ($3 = '' OR u.id = $3)
		ORDER BY m.updated_at DESC, m.id
		LIMIT $4 OFFSET $5`, q, likePattern(q), ownerID, limit, offset)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var list []Module
	for rows.Next() {
		m, err := scanModule(rows)
		if err != nil {
			return nil, err
		}
		list = append(list, m)
	}
	return list, rows.Err()
}

// InsertModule is used by the demo data (the editor comes later).
func (s *Store) InsertModule(ctx context.Context, m Module) error {
	plates, err := json.Marshal(m.Plates)
	if err != nil {
		return err
	}
	_, err = s.pool.Exec(ctx, `
		INSERT INTO modules (id, owner_id, name, width, height, visibility, description, project_url,
		                     plates, base_studs, copies, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $12)`,
		m.ID, m.OwnerID, m.Name, m.Width, m.Height, m.Visibility, m.Description, m.ProjectURL,
		plates, m.BaseStuds, m.Copies, m.UpdatedAt)
	return err
}
