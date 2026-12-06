-- Sessions move to the scs library (tech/01, 5 Dec 2026). This is the table
-- its PostgreSQL store (pgxstore) expects: the token as it is, the session
-- data (the user's ID and the absolute limit) encoded by scs, and the time it
-- expires. Existing sign-ins end once; members sign in again.
DROP TABLE sessions;

CREATE TABLE sessions (
    token  text PRIMARY KEY,
    data   bytea NOT NULL,
    expiry timestamptz NOT NULL
);
CREATE INDEX sessions_expiry_idx ON sessions (expiry);
