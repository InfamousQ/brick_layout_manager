-- The append-only activity log (rule 66), for now with module entries only:
-- created, edited, renamed, published, hidden, duplicated, deleted.
-- An entry outlives its module (no foreign key on module_id) and its actor
-- (shown as "Deleted member" once the account is gone, rule 68).
CREATE TABLE activity_log (
    id          bigserial PRIMARY KEY,
    at          timestamptz NOT NULL DEFAULT now(),
    actor_id    text REFERENCES users (id) ON DELETE SET NULL,
    action      text NOT NULL,
    module_id   text,
    module_name text NOT NULL DEFAULT '',
    details     text NOT NULL DEFAULT ''
);
CREATE INDEX activity_log_module ON activity_log (module_id, at DESC);
