-- +goose Up
-- Users who can log in, and their login sessions.
-- plant_id and employee_id get their foreign keys in 0002_masters (plants and employees come there).
-- user_machines also comes in 0002_masters, because it needs the machines table.

CREATE TABLE users (
    id            bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    username      text        NOT NULL,
    full_name     text        NOT NULL DEFAULT '',
    role          text        NOT NULL CHECK (role IN ('admin', 'operator')),
    plant_id      bigint,
    employee_id   bigint,
    password_hash text        NOT NULL,
    active        boolean     NOT NULL DEFAULT true,
    last_login_at timestamptz,
    created_at    timestamptz NOT NULL DEFAULT now(),
    updated_at    timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT users_username_not_blank CHECK (btrim(username) <> '')
);

-- Usernames are unique without caring about upper or lower case.
CREATE UNIQUE INDEX users_username_lower_uq ON users (lower(username));

-- One row per login. The cookie holds a random token; we only store its SHA-256 hash.
CREATE TABLE sessions (
    token_hash   bytea       PRIMARY KEY,
    user_id      bigint      NOT NULL REFERENCES users (id),
    created_at   timestamptz NOT NULL DEFAULT now(),
    expires_at   timestamptz NOT NULL,
    last_seen_at timestamptz NOT NULL DEFAULT now(),
    ip           text        NOT NULL DEFAULT '',
    user_agent   text        NOT NULL DEFAULT ''
);

CREATE INDEX sessions_user_idx    ON sessions (user_id);
CREATE INDEX sessions_expires_idx ON sessions (expires_at);

-- +goose Down
DROP TABLE sessions;
DROP TABLE users;
