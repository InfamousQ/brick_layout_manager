-- Layouts (8 Dec 2026, rules 85–92): a member arranges modules and other
-- layouts on a stud grid of its own. Visibility works as for modules.
CREATE TABLE layouts (
    id          text PRIMARY KEY,                           -- opaque, e.g. l_…
    owner_id    text NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    name        text NOT NULL CHECK (char_length(name) BETWEEN 1 AND 100),
    width       integer NOT NULL CHECK (width BETWEEN 1 AND 4000),
    height      integer NOT NULL CHECK (height BETWEEN 1 AND 4000),
    visibility  text NOT NULL DEFAULT 'hidden' CHECK (visibility IN ('public', 'hidden', 'admin-hidden')),
    description text NOT NULL DEFAULT '' CHECK (char_length(description) <= 2000),
    created_at  timestamptz NOT NULL DEFAULT now(),
    updated_at  timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX layouts_owner ON layouts (owner_id);
CREATE INDEX layouts_public_recent ON layouts (updated_at DESC) WHERE visibility = 'public';

-- The items of a layout, in drawing order (position 0 = bottom). ref_id is the
-- module or layout placed. It has no foreign key on purpose: when that module
-- or layout is deleted, the item stays as a "Not available" placeholder with
-- its last known name and size (rule 91). A save replaces all of a layout's
-- items. Rows of their own (unlike plates) so that loops can be found with a
-- recursive query (rule 87) and the layouts using a module can be found.
CREATE TABLE layout_items (
    layout_id   text NOT NULL REFERENCES layouts (id) ON DELETE CASCADE,
    position    integer NOT NULL,
    kind        text NOT NULL CHECK (kind IN ('module', 'layout')),
    ref_id      text NOT NULL,
    x           integer NOT NULL,
    y           integer NOT NULL,
    rotation    integer NOT NULL CHECK (rotation IN (0, 90, 180, 270)),
    last_name   text NOT NULL DEFAULT '',
    last_width  integer NOT NULL,
    last_height integer NOT NULL,
    PRIMARY KEY (layout_id, position),
    CONSTRAINT layout_items_not_itself CHECK (kind <> 'layout' OR ref_id <> layout_id)
);
CREATE INDEX layout_items_ref ON layout_items (ref_id);
