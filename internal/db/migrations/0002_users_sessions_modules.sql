-- Users, sessions and modules (tech/01, "Data storage").

CREATE TABLE users (
    id              text PRIMARY KEY,                       -- opaque, e.g. u_…
    email           text NOT NULL,                          -- stored lowercase
    display_name    text NOT NULL,
    password_hash   text,                                   -- NULL allowed for later social sign-in
    bio             text NOT NULL DEFAULT '' CHECK (char_length(bio) <= 2000),
    website_url     text NOT NULL DEFAULT '' CHECK (char_length(website_url) <= 2000),
    roles           text[] NOT NULL DEFAULT '{member}',
    status          text NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'blocked')),
    email_confirmed boolean NOT NULL DEFAULT false,
    created_at      timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT users_email_unique UNIQUE (email),
    CONSTRAINT users_roles_valid CHECK (roles <@ ARRAY['member', 'coordinator', 'admin'] AND 'member' = ANY (roles))
);

-- Display names are unique ignoring upper/lower case (rule 61).
CREATE UNIQUE INDEX users_display_name_unique ON users (lower(display_name));

-- Server-side sessions: only a hash of the cookie's token is stored (tech/01).
CREATE TABLE sessions (
    token_hash          bytea PRIMARY KEY,
    user_id             text NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    created_at          timestamptz NOT NULL DEFAULT now(),
    renewed_at          timestamptz NOT NULL DEFAULT now(),
    expires_at          timestamptz NOT NULL,                -- idle limit, extended while used
    absolute_expires_at timestamptz NOT NULL                 -- fixed limit from sign-in
);
CREATE INDEX sessions_user ON sessions (user_id);

-- Rectangles are one ordered list inside the module, not rows of their own (tech/01).
CREATE TABLE modules (
    id          text PRIMARY KEY,                           -- opaque, e.g. m_…
    owner_id    text NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    name        text NOT NULL CHECK (char_length(name) BETWEEN 1 AND 100),
    width       integer NOT NULL CHECK (width BETWEEN 1 AND 128),
    height      integer NOT NULL CHECK (height BETWEEN 1 AND 128),
    visibility  text NOT NULL DEFAULT 'hidden' CHECK (visibility IN ('public', 'hidden', 'admin-hidden')),
    description text NOT NULL DEFAULT '' CHECK (char_length(description) <= 2000),
    project_url text NOT NULL DEFAULT '' CHECK (char_length(project_url) <= 2000),
    rectangles  jsonb NOT NULL DEFAULT '[]' CHECK (jsonb_typeof(rectangles) = 'array'),
    created_at  timestamptz NOT NULL DEFAULT now(),
    updated_at  timestamptz NOT NULL DEFAULT now(),
    -- An empty module can't be public (rule 64).
    CONSTRAINT modules_public_not_empty CHECK (visibility <> 'public' OR jsonb_array_length(rectangles) > 0)
);
CREATE INDEX modules_owner ON modules (owner_id);
CREATE INDEX modules_public_recent ON modules (updated_at DESC) WHERE visibility = 'public';
