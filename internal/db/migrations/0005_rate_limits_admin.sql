-- Rate limits (tech/01): one counter per key and fixed time window. A key is
-- an action, the window's length and a client address or a hashed email,
-- e.g. "sign-up/ip/1h0m0s:203.0.113.7" (limitKey in internal/web/limits.go).
-- Rows are short-lived; old windows are deleted by DeleteOldRateLimits.
CREATE TABLE rate_limits (
    key          text NOT NULL,
    window_start timestamptz NOT NULL,
    hits         integer NOT NULL,
    PRIMARY KEY (key, window_start)
);
CREATE INDEX rate_limits_window ON rate_limits (window_start);

-- Admin and account entries in the activity log (rule 66) name the member they
-- are about. No foreign key, like module_id: an entry outlives the account
-- (rule 68).
ALTER TABLE activity_log ADD COLUMN subject_user_id text;
CREATE INDEX activity_log_subject ON activity_log (subject_user_id, at DESC) WHERE subject_user_id IS NOT NULL;

-- App-wide settings live in app_meta (key → value); sign-up is open unless
-- the "sign_up_open" row says "off".
