-- +goose Up
-- Filled logsheets. Values live in data (jsonb), grouped by form code.
-- Nothing is deleted: a wrong entry is set to void.

CREATE TABLE entries (
    id             bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    logsheet_id    bigint      NOT NULL REFERENCES logsheets (id),
    version_id     bigint      NOT NULL REFERENCES logsheet_versions (id),
    machine_id     bigint      NOT NULL REFERENCES machines (id),
    shift_id       bigint      NOT NULL REFERENCES shifts (id),
    entry_date     date        NOT NULL,
    status         text        NOT NULL DEFAULT 'draft' CHECK (status IN ('draft', 'submitted', 'void')),
    data           jsonb       NOT NULL DEFAULT '{}',
    lock_version   int         NOT NULL DEFAULT 1,     -- goes up on every save; stops lost updates
    created_by     bigint      NOT NULL REFERENCES users (id),
    created_at     timestamptz NOT NULL DEFAULT now(),
    updated_by     bigint      NOT NULL REFERENCES users (id),
    updated_at     timestamptz NOT NULL DEFAULT now(),
    submitted_by   bigint      REFERENCES users (id),
    submitted_at   timestamptz,
    reopen_reason  text        NOT NULL DEFAULT '',
    void_reason    text        NOT NULL DEFAULT ''
);

-- One live entry per logsheet + machine + date + shift.
CREATE UNIQUE INDEX entries_one_live ON entries (logsheet_id, machine_id, entry_date, shift_id) WHERE status <> 'void';
CREATE INDEX entries_date_idx    ON entries (entry_date);
CREATE INDEX entries_creator_idx ON entries (created_by, entry_date);

-- Change log: every save, submit, reopen and void.
CREATE TABLE entry_log (
    id       bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    entry_id bigint      NOT NULL REFERENCES entries (id),
    action   text        NOT NULL CHECK (action IN ('create', 'save', 'submit', 'reopen', 'void')),
    user_id  bigint      NOT NULL REFERENCES users (id),
    at       timestamptz NOT NULL DEFAULT now(),
    changes  jsonb       NOT NULL DEFAULT '[]',     -- [{"path": "F02.rows.0.weight", "old": 1, "new": 2}]
    reason   text        NOT NULL DEFAULT ''
);
CREATE INDEX entry_log_entry_idx ON entry_log (entry_id, at);

-- +goose Down
DROP TABLE entry_log;
DROP TABLE entries;
