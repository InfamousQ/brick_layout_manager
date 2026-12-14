-- Comments and layout notes (10 Dec 2026, rules 95–103).

-- Layout items get lasting IDs, kept from save to save, so a layout note
-- stays with its item while the item is moved, turned or reordered (rule 100).
-- Items saved before this get one each now.
ALTER TABLE layout_items ADD COLUMN item_id text;
UPDATE layout_items SET item_id = 'i_' || substr(md5(layout_id || ':' || position || ':' || random()::text), 1, 20);
ALTER TABLE layout_items ALTER COLUMN item_id SET NOT NULL;
ALTER TABLE layout_items ADD CONSTRAINT layout_items_item_unique UNIQUE (layout_id, item_id);

-- The owner can turn comments off; they're hidden, not deleted (rule 96).
ALTER TABLE modules ADD COLUMN comments_on boolean NOT NULL DEFAULT true;
ALTER TABLE layouts ADD COLUMN comments_on boolean NOT NULL DEFAULT true;

-- How each member wants comments listed (rule 103).
ALTER TABLE users ADD COLUMN comment_order text NOT NULL DEFAULT 'oldest'
	CONSTRAINT users_comment_order_known CHECK (comment_order IN ('oldest', 'latest'));

-- One table for comments and layout notes, so both share the tree, editing
-- and deleting (tech/01). A comment is on a module or a layout. A layout note
-- is on a layout and one placed item in it (item_id), and remembers what that
-- item places (about_kind, about_id – no foreign key, so the note outlives a
-- deleted module, rule 100 – and its name when the note was written), so it
-- can be found from the placed module or layout (rule 99) and stays readable
-- once the item is removed. A reply copies its parent's target, so a thread
-- is found with one condition.
--
-- Deleting a module or layout deletes its comments and notes; deleting a
-- comment deletes its replies all the way down (rule 96); deleting a member
-- deletes what they wrote, with the replies under it (rule 97).
CREATE TABLE comments (
    id          text PRIMARY KEY,                       -- opaque, e.g. c_…
    module_id   text REFERENCES modules (id) ON DELETE CASCADE,
    layout_id   text REFERENCES layouts (id) ON DELETE CASCADE,
    item_id     text,
    about_kind  text CHECK (about_kind IN ('module', 'layout')),
    about_id    text,
    about_name  text NOT NULL DEFAULT '',
    parent_id   text REFERENCES comments (id) ON DELETE CASCADE,
    author_id   text NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    body        text NOT NULL CHECK (char_length(body) BETWEEN 1 AND 2000),
    created_at  timestamptz NOT NULL DEFAULT now(),
    edited_at   timestamptz,
    CONSTRAINT comments_one_target CHECK ((module_id IS NULL) <> (layout_id IS NULL)),
    CONSTRAINT comments_note_whole CHECK (
        (item_id IS NULL) = (about_id IS NULL) AND (item_id IS NULL) = (about_kind IS NULL)
        AND (item_id IS NULL OR layout_id IS NOT NULL))
);
CREATE INDEX comments_module ON comments (module_id, created_at) WHERE module_id IS NOT NULL;
CREATE INDEX comments_layout ON comments (layout_id, created_at) WHERE layout_id IS NOT NULL;
CREATE INDEX comments_about ON comments (about_kind, about_id) WHERE about_id IS NOT NULL;
CREATE INDEX comments_parent ON comments (parent_id) WHERE parent_id IS NOT NULL;
CREATE INDEX comments_author ON comments (author_id, created_at DESC);

-- Deletions of comments by an item's owner or an admin are logged (rule 96);
-- for a layout's comments and notes the entry names the layout.
ALTER TABLE activity_log ADD COLUMN layout_id text;
