package db

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/InfamousQ/brick_layout_manager/internal/domain"
)

// Layouts (rules 85–92): a member's arrangement of modules and other layouts.

// ErrLoop: the layout would end up containing itself (rule 87).
var ErrLoop = errors.New("layout would contain itself")

// ItemError is a save refused because of one item: it may not be placed
// (domain.ItemNotAvailable) or it would make a loop (domain.ItemLoop).
type ItemError struct {
	Index int
	Code  string
}

func (e *ItemError) Error() string { return fmt.Sprintf("item %d: %s", e.Index+1, e.Code) }

// layoutNestingLock serialises saves that place layouts, so two saves at the
// same moment can't make a loop together (rule 87, tech/01).
const layoutNestingLock = 727276

// LayoutItem is an item as stored: what the API exchanges, plus the last
// known name and size of what it places, for the "Not available"
// placeholder once that is hidden or deleted (rule 91).
type LayoutItem struct {
	domain.LayoutItem
	LastName              string
	LastWidth, LastHeight int
}

type Layout struct {
	ID, Name             string
	Width, Height        int
	Visibility           string
	Description          string
	Copies               int  // how many the owner has (rule 94)
	CommentsOn           bool // members may comment (rule 96)
	OwnerID, OwnerName   string
	OwnerStatus          string
	CreatedAt, UpdatedAt time.Time
	Items                []LayoutItem // nil when not loaded
}

const layoutColumns = `l.id, l.name, l.width, l.height, l.visibility, l.description, l.copies, l.comments_on,
	u.id, u.display_name, u.status, l.created_at, l.updated_at`

func scanLayout(row pgx.Row) (Layout, error) {
	var l Layout
	err := row.Scan(&l.ID, &l.Name, &l.Width, &l.Height, &l.Visibility, &l.Description, &l.Copies, &l.CommentsOn,
		&l.OwnerID, &l.OwnerName, &l.OwnerStatus, &l.CreatedAt, &l.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return l, ErrNotFound
	}
	return l, err
}

// queryer is a pool or a transaction.
type queryer interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
}

func queryLayouts(ctx context.Context, q queryer, sql string, args ...any) ([]Layout, error) {
	rows, err := q.Query(ctx, sql, args...)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (Layout, error) { return scanLayout(r) })
}

// loadItems fills in the items of the given layouts, in drawing order.
func loadItems(ctx context.Context, q queryer, layouts []Layout) error {
	if len(layouts) == 0 {
		return nil
	}
	ids := make([]string, len(layouts))
	index := make(map[string]int, len(layouts))
	for i := range layouts {
		ids[i] = layouts[i].ID
		index[layouts[i].ID] = i
		layouts[i].Items = []LayoutItem{}
	}
	rows, err := q.Query(ctx, `
		SELECT layout_id, item_id, kind, ref_id, x, y, rotation, last_name, last_width, last_height
		FROM layout_items WHERE layout_id = ANY($1)
		ORDER BY layout_id, position`, ids)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var id string
		var it LayoutItem
		if err := rows.Scan(&id, &it.ID, &it.Kind, &it.Ref, &it.X, &it.Y, &it.Rotation, &it.LastName, &it.LastWidth, &it.LastHeight); err != nil {
			return err
		}
		l := &layouts[index[id]]
		l.Items = append(l.Items, it)
	}
	return rows.Err()
}

// MyLayouts lists one member's layouts with their items, most recently
// changed first; q searches names (US-7.1). Admin-hidden layouts are
// included; the API turns them into locked stubs.
func (s *Store) MyLayouts(ctx context.Context, ownerID, q string) ([]Layout, error) {
	list, err := queryLayouts(ctx, s.pool, `
		SELECT `+layoutColumns+`
		FROM layouts l JOIN users u ON u.id = l.owner_id
		WHERE l.owner_id = $1 AND ($2 = '' OR l.name ILIKE $3)
		ORDER BY l.updated_at DESC, l.id
		LIMIT 500`, ownerID, q, likePattern(q))
	if err != nil {
		return nil, err
	}
	return list, loadItems(ctx, s.pool, list)
}

// PublicLayouts lists the public, non-empty layouts of active members with
// their items, most recently changed first: the gallery, profiles, the front
// page and the add picker (rule 93). q searches layout names and owners'
// display names; ownerID limits it to one member.
func (s *Store) PublicLayouts(ctx context.Context, q, ownerID string, limit, offset int) ([]Layout, error) {
	list, err := queryLayouts(ctx, s.pool, `
		SELECT `+layoutColumns+`
		FROM layouts l JOIN users u ON u.id = l.owner_id
		WHERE l.visibility = 'public' AND u.status = 'active'
		  AND EXISTS (SELECT 1 FROM layout_items li WHERE li.layout_id = l.id)
		  AND ($1 = '' OR l.name ILIKE $2 OR u.display_name ILIKE $2)
		  AND ($3 = '' OR u.id = $3)
		ORDER BY l.updated_at DESC, l.id
		LIMIT $4 OFFSET $5`, q, likePattern(q), ownerID, limit, offset)
	if err != nil {
		return nil, err
	}
	return list, loadItems(ctx, s.pool, list)
}

// InsertLayout is used by the demo data: a layout with its items as given,
// each with its ID.
func (s *Store) InsertLayout(ctx context.Context, l Layout) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `
			INSERT INTO layouts (id, owner_id, name, width, height, visibility, description, copies, created_at, updated_at)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $9)`,
			l.ID, l.OwnerID, l.Name, l.Width, l.Height, l.Visibility, l.Description, l.Copies, l.UpdatedAt); err != nil {
			return err
		}
		for i, it := range l.Items {
			if _, err := tx.Exec(ctx, `
				INSERT INTO layout_items (layout_id, position, item_id, kind, ref_id, x, y, rotation, last_name, last_width, last_height)
				VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)`,
				l.ID, i, it.ID, it.Kind, it.Ref, it.X, it.Y, it.Rotation, it.LastName, it.LastWidth, it.LastHeight); err != nil {
				return err
			}
		}
		return nil
	})
}

// Layout returns one layout with its items.
func (s *Store) Layout(ctx context.Context, id string) (Layout, error) {
	return layoutWithItems(ctx, s.pool, id)
}

func layoutWithItems(ctx context.Context, q queryer, id string) (Layout, error) {
	list, err := queryLayouts(ctx, q, `
		SELECT `+layoutColumns+` FROM layouts l JOIN users u ON u.id = l.owner_id WHERE l.id = $1`, id)
	if err != nil {
		return Layout{}, err
	}
	if len(list) == 0 {
		return Layout{}, ErrNotFound
	}
	return list[0], loadItems(ctx, q, list)
}

// Placing is a layout that places a module or layout, and how many times.
type Placing struct {
	Layout
	Times int
}

// withExtra scans a row's leading columns as usual and the extra ones after
// them into extra.
type withExtra struct {
	pgx.Row
	extra []any
}

func (r withExtra) Scan(dest ...any) error { return r.Row.Scan(append(dest, r.extra...)...) }

// LayoutsPlacing lists the layouts that place the given module or layout
// ("module" or "layout") themselves – not through another layout – each with
// how many times, most recently changed first, without their items. Nothing
// is filtered: the API keeps those the viewer may see (rule 49).
func (s *Store) LayoutsPlacing(ctx context.Context, kind, id string) ([]Placing, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT `+layoutColumns+`, p.times
		FROM (SELECT layout_id, count(*) AS times FROM layout_items
		      WHERE kind = $1 AND ref_id = $2 GROUP BY layout_id) p
		JOIN layouts l ON l.id = p.layout_id
		JOIN users u ON u.id = l.owner_id
		ORDER BY l.updated_at DESC, l.id`, kind, id)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (Placing, error) {
		var p Placing
		var err error
		p.Layout, err = scanLayout(withExtra{r, []any{&p.Times}})
		return p, err
	})
}

// LayoutTree returns every layout reachable from the given ones through
// their items, the given ones included, with their items, and every module
// those items place. Nothing is filtered: the API decides what the viewer
// may see (rules 90, 91).
func (s *Store) LayoutTree(ctx context.Context, rootIDs []string) (map[string]Layout, map[string]Module, error) {
	layouts := map[string]Layout{}
	modules := map[string]Module{}
	if len(rootIDs) == 0 {
		return layouts, modules, nil
	}
	list, err := queryLayouts(ctx, s.pool, `
		WITH RECURSIVE reach(id) AS (
			SELECT unnest($1::text[])
			UNION
			SELECT li.ref_id FROM layout_items li JOIN reach r ON li.layout_id = r.id WHERE li.kind = 'layout'
		)
		SELECT `+layoutColumns+`
		FROM layouts l JOIN users u ON u.id = l.owner_id
		WHERE l.id IN (SELECT id FROM reach)`, rootIDs)
	if err != nil {
		return nil, nil, err
	}
	if err := loadItems(ctx, s.pool, list); err != nil {
		return nil, nil, err
	}
	var moduleIDs []string
	for _, l := range list {
		layouts[l.ID] = l
		for _, it := range l.Items {
			if it.Kind == "module" {
				moduleIDs = append(moduleIDs, it.Ref)
			}
		}
	}
	if len(moduleIDs) == 0 {
		return layouts, modules, nil
	}
	rows, err := s.pool.Query(ctx, `
		SELECT `+moduleColumns+` FROM modules m JOIN users u ON u.id = m.owner_id WHERE m.id = ANY($1)`, moduleIDs)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	for rows.Next() {
		m, err := scanModule(rows)
		if err != nil {
			return nil, nil, err
		}
		modules[m.ID] = m
	}
	return layouts, modules, rows.Err()
}

// CreateLayout adds a new, empty, Hidden layout (rule 90, US-7.2).
func (s *Store) CreateLayout(ctx context.Context, id, ownerID, name string, width, height int) (Layout, error) {
	if _, err := s.pool.Exec(ctx, `
		INSERT INTO layouts (id, owner_id, name, width, height) VALUES ($1, $2, $3, $4, $5)`,
		id, ownerID, name, width, height); err != nil {
		return Layout{}, err
	}
	return s.Layout(ctx, id)
}

// LayoutSave is the whole layout as the layout editor's autosave sends it.
type LayoutSave struct {
	Name, Description string
	Width, Height     int
	Items             []domain.LayoutItem
	BaseUpdatedAt     time.Time
}

// SaveLayout replaces a layout's content; every item must have its ID. It is refused with ErrConflict when
// the layout changed since BaseUpdatedAt (rule 92), and with an *ItemError
// when an item may not be placed (rule 86) or would make a loop (rule 87).
// Items already in the layout may stay even when what they place is no
// longer available: they are its placeholders (rule 91).
func (s *Store) SaveLayout(ctx context.Context, v domain.Viewer, id string, in LayoutSave) (Layout, error) {
	var l Layout
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		cur, err := ownLayoutForUpdate(ctx, tx, v.UserID, id)
		if err != nil {
			return err
		}
		if !cur.updatedAt.Equal(in.BaseUpdatedAt) {
			return ErrConflict
		}
		items, err := checkItems(ctx, tx, v, id, in.Items)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `
			UPDATE layouts l SET name = $2, width = $3, height = $4, description = $5,
			       updated_at = greatest(now(), l.updated_at + interval '1 microsecond')
			WHERE l.id = $1`, id, in.Name, in.Width, in.Height, in.Description); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `DELETE FROM layout_items WHERE layout_id = $1`, id); err != nil {
			return err
		}
		rows := make([][]any, len(items))
		for i, it := range items {
			rows[i] = []any{id, i, it.ID, it.Kind, it.Ref, it.X, it.Y, it.Rotation, it.LastName, it.LastWidth, it.LastHeight}
		}
		if _, err := tx.CopyFrom(ctx, pgx.Identifier{"layout_items"},
			[]string{"layout_id", "position", "item_id", "kind", "ref_id", "x", "y", "rotation", "last_name", "last_width", "last_height"},
			pgx.CopyFromRows(rows)); err != nil {
			return err
		}
		l, err = layoutWithItems(ctx, tx, id)
		return err
	})
	return l, err
}

type placeable struct {
	name, visibility, ownerID, ownerStatus string
	width, height                          int
}

// checkItems decides whether each item may be in the layout and fills in
// the last known name and size of what it places.
func checkItems(ctx context.Context, tx pgx.Tx, v domain.Viewer, layoutID string, in []domain.LayoutItem) ([]LayoutItem, error) {
	type key struct{ kind, ref string }
	before := map[key]LayoutItem{}
	rows, err := tx.Query(ctx, `
		SELECT kind, ref_id, last_name, last_width, last_height FROM layout_items WHERE layout_id = $1`, layoutID)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var it LayoutItem
		if err := rows.Scan(&it.Kind, &it.Ref, &it.LastName, &it.LastWidth, &it.LastHeight); err != nil {
			rows.Close()
			return nil, err
		}
		before[key{it.Kind, it.Ref}] = it
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}

	var moduleIDs, layoutIDs []string
	for _, it := range in {
		if it.Kind == "module" {
			moduleIDs = append(moduleIDs, it.Ref)
		} else {
			layoutIDs = append(layoutIDs, it.Ref)
		}
	}
	found := map[key]placeable{}
	for kind, q := range map[string]string{
		"module": `SELECT m.id, m.name, m.width, m.height, m.visibility, m.owner_id, u.status
		           FROM modules m JOIN users u ON u.id = m.owner_id WHERE m.id = ANY($1)`,
		"layout": `SELECT l.id, l.name, l.width, l.height, l.visibility, l.owner_id, u.status
		           FROM layouts l JOIN users u ON u.id = l.owner_id WHERE l.id = ANY($1)`,
	} {
		ids := moduleIDs
		if kind == "layout" {
			ids = layoutIDs
		}
		if len(ids) == 0 {
			continue
		}
		rows, err := tx.Query(ctx, q, ids)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var id string
			var p placeable
			if err := rows.Scan(&id, &p.name, &p.width, &p.height, &p.visibility, &p.ownerID, &p.ownerStatus); err != nil {
				rows.Close()
				return nil, err
			}
			found[key{kind, id}] = p
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return nil, err
		}
	}

	out := make([]LayoutItem, len(in))
	for i, it := range in {
		k := key{it.Kind, it.Ref}
		prev, wasThere := before[k]
		p, exists := found[k]
		switch {
		case exists && (wasThere || domain.CanUse(v, p.ownerID, p.ownerStatus, p.visibility)):
			out[i] = LayoutItem{LayoutItem: it, LastName: p.name, LastWidth: p.width, LastHeight: p.height}
		case !exists && wasThere:
			out[i] = LayoutItem{LayoutItem: it, LastName: prev.LastName, LastWidth: prev.LastWidth, LastHeight: prev.LastHeight}
		default:
			return nil, &ItemError{Index: i, Code: domain.ItemNotAvailable}
		}
	}

	if len(layoutIDs) > 0 {
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock($1)`, layoutNestingLock); err != nil {
			return nil, err
		}
		start, err := loopThrough(ctx, tx, layoutID, layoutIDs)
		if err != nil {
			return nil, err
		}
		if start != "" {
			for i, it := range in {
				if it.Kind == "layout" && it.Ref == start {
					return nil, &ItemError{Index: i, Code: domain.ItemLoop}
				}
			}
		}
	}
	return out, nil
}

// loopThrough returns one of children from which layoutID can be reached
// through layout items – or which is layoutID itself – or "" when none can
// (rule 87). It follows every layout, whoever owns it and whether or not
// the member may see it. UNION (not UNION ALL) stops at pairs already seen.
func loopThrough(ctx context.Context, q queryer, layoutID string, children []string) (string, error) {
	rows, err := q.Query(ctx, `
		WITH RECURSIVE reach(start, id) AS (
			SELECT c, c FROM unnest($1::text[]) AS c
			UNION
			SELECT r.start, li.ref_id FROM reach r JOIN layout_items li ON li.layout_id = r.id AND li.kind = 'layout'
		)
		SELECT start FROM reach WHERE id = $2 LIMIT 1`, children, layoutID)
	if err != nil {
		return "", err
	}
	starts, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil || len(starts) == 0 {
		return "", err
	}
	return starts[0], nil
}

// CanContain answers the add picker: may the member place layout childID in
// their layout id? ErrNotFound when either isn't theirs to use, ErrLoop when
// it would make a loop (rule 87).
func (s *Store) CanContain(ctx context.Context, v domain.Viewer, id, childID string) error {
	var owner, visibility string
	err := s.pool.QueryRow(ctx, `SELECT owner_id, visibility FROM layouts WHERE id = $1`, id).Scan(&owner, &visibility)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && owner != v.UserID) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	if visibility == "admin-hidden" {
		return ErrAdminHidden
	}
	var childOwner, childVisibility, childStatus string
	err = s.pool.QueryRow(ctx, `
		SELECT l.owner_id, l.visibility, u.status FROM layouts l JOIN users u ON u.id = l.owner_id WHERE l.id = $1`,
		childID).Scan(&childOwner, &childVisibility, &childStatus)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && !domain.CanUse(v, childOwner, childStatus, childVisibility)) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	start, err := loopThrough(ctx, s.pool, id, []string{childID})
	if err != nil {
		return err
	}
	if start != "" {
		return ErrLoop
	}
	return nil
}

// SetLayoutVisibility switches the owner's layout between public and hidden
// (rule 90). Like a module's, it isn't an edit of the design.
func (s *Store) SetLayoutVisibility(ctx context.Context, userID, id, visibility string) (Layout, error) {
	var l Layout
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if _, err := ownLayoutForUpdate(ctx, tx, userID, id); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE layouts SET visibility = $2 WHERE id = $1`, id, visibility); err != nil {
			return err
		}
		var err error
		l, err = layoutWithItems(ctx, tx, id)
		return err
	})
	return l, err
}

// SetLayoutCopies records how many copies the owner has (rule 94); "last
// changed" stays.
func (s *Store) SetLayoutCopies(ctx context.Context, userID, id string, copies int) (Layout, error) {
	var l Layout
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if _, err := ownLayoutForUpdate(ctx, tx, userID, id); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE layouts SET copies = $2 WHERE id = $1`, id, copies); err != nil {
			return err
		}
		var err error
		l, err = layoutWithItems(ctx, tx, id)
		return err
	})
	return l, err
}

// RenameLayout changes only the name, from My layouts. It is an edit: a
// layout editor open elsewhere gets a conflict on its next save.
func (s *Store) RenameLayout(ctx context.Context, userID, id, name string) (Layout, error) {
	var l Layout
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		cur, err := ownLayoutForUpdate(ctx, tx, userID, id)
		if err != nil {
			return err
		}
		if name != cur.name {
			if _, err := tx.Exec(ctx, `
				UPDATE layouts l SET name = $2, updated_at = greatest(now(), l.updated_at + interval '1 microsecond')
				WHERE l.id = $1`, id, name); err != nil {
				return err
			}
		}
		l, err = layoutWithItems(ctx, tx, id)
		return err
	})
	return l, err
}

// DeleteLayout deletes the owner's layout, whatever its visibility. The
// layouts that contain it keep a placeholder with its name and size (rule 91);
// the modules and layouts it contains aren't touched.
func (s *Store) DeleteLayout(ctx context.Context, userID, id string) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		var name string
		var width, height int
		err := tx.QueryRow(ctx, `DELETE FROM layouts WHERE id = $1 AND owner_id = $2 RETURNING name, width, height`,
			id, userID).Scan(&name, &width, &height)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		return keepLastKnown(ctx, tx, "layout", id, name, width, height)
	})
}

// keepLastKnown records a deleted module's or layout's final name and size
// in the layout items that place it (rule 91).
func keepLastKnown(ctx context.Context, tx pgx.Tx, kind, id, name string, width, height int) error {
	_, err := tx.Exec(ctx, `
		UPDATE layout_items SET last_name = $3, last_width = $4, last_height = $5
		WHERE kind = $1 AND ref_id = $2`, kind, id, name, width, height)
	return err
}

type lockedLayout struct {
	name      string
	updatedAt time.Time
}

// ownLayoutForUpdate locks the user's own layout for a change. Someone
// else's is ErrNotFound; an admin-hidden one is ErrAdminHidden (rule 90).
func ownLayoutForUpdate(ctx context.Context, tx pgx.Tx, userID, id string) (lockedLayout, error) {
	var l lockedLayout
	var owner, visibility string
	err := tx.QueryRow(ctx, `SELECT owner_id, name, visibility, updated_at FROM layouts WHERE id = $1 FOR UPDATE`, id).
		Scan(&owner, &l.name, &visibility, &l.updatedAt)
	switch {
	case errors.Is(err, pgx.ErrNoRows) || (err == nil && owner != userID):
		return l, ErrNotFound
	case err != nil:
		return l, err
	case visibility == "admin-hidden":
		return l, ErrAdminHidden
	}
	return l, nil
}
