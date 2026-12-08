-- Copies (8 Dec 2026, rule 94): how many of a module or layout its owner
-- has; layout designs warn when they place more. 0 = designed, not built.
ALTER TABLE modules ADD COLUMN copies smallint NOT NULL DEFAULT 1 CHECK (copies BETWEEN 0 AND 99);
ALTER TABLE layouts ADD COLUMN copies smallint NOT NULL DEFAULT 1 CHECK (copies BETWEEN 0 AND 99);
