-- Proof of concept: a first migration, to prove migrations run at start-up.
-- app_meta will later hold small app-wide values such as the time of the last
-- daily clean-up (tech/01).
CREATE TABLE app_meta (
    key        text PRIMARY KEY,
    value      text NOT NULL,
    updated_at timestamptz NOT NULL DEFAULT now()
);
