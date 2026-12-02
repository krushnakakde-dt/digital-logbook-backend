-- +goose Up
-- Logsheet definitions: logsheet -> version (rev) -> form (ordered, one layout) -> field (ordered).
-- Only a draft version can change. A published version is frozen.

CREATE TABLE logsheets (
    id         bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    code       text        NOT NULL UNIQUE,           -- e.g. LDC-RBD
    name       text        NOT NULL,
    plant_id   bigint      NOT NULL REFERENCES plants (id),
    process    text        NOT NULL DEFAULT '',
    doc_no     text        NOT NULL DEFAULT '',
    frequency  text        NOT NULL DEFAULT 'shift' CHECK (frequency IN ('shift', 'day')),
    active     boolean     NOT NULL DEFAULT true,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now()
);

-- Which machines use a logsheet.
CREATE TABLE logsheet_machines (
    logsheet_id bigint NOT NULL REFERENCES logsheets (id),
    machine_id  bigint NOT NULL REFERENCES machines (id),
    PRIMARY KEY (logsheet_id, machine_id)
);
CREATE INDEX logsheet_machines_machine_idx ON logsheet_machines (machine_id);

CREATE TABLE logsheet_versions (
    id           bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    logsheet_id  bigint      NOT NULL REFERENCES logsheets (id),
    rev          int         NOT NULL,
    status       text        NOT NULL DEFAULT 'draft' CHECK (status IN ('draft', 'published', 'retired')),
    based_on_rev int,
    created_at   timestamptz NOT NULL DEFAULT now(),
    created_by   bigint      REFERENCES users (id),
    published_at timestamptz,
    published_by bigint      REFERENCES users (id),
    UNIQUE (logsheet_id, rev)
);
-- At most one published and at most one draft version per logsheet.
CREATE UNIQUE INDEX logsheet_versions_one_published ON logsheet_versions (logsheet_id) WHERE status = 'published';
CREATE UNIQUE INDEX logsheet_versions_one_draft     ON logsheet_versions (logsheet_id) WHERE status = 'draft';

CREATE TABLE form_defs (
    id          bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    version_id  bigint      NOT NULL REFERENCES logsheet_versions (id),
    code        text        NOT NULL,                 -- key in entries.data, e.g. F01
    name        text        NOT NULL,
    layout      text        NOT NULL CHECK (layout IN ('header', 'table', 'matrix', 'header_table', 'matrix_header')),
    sort_order  int         NOT NULL DEFAULT 0,
    matrix_rows jsonb       NOT NULL DEFAULT '[]',    -- [{"key": "NO_PLAN", "label": "No Plan"}] for matrix layouts
    min_rows    int         NOT NULL DEFAULT 0,       -- table layouts: rows shown at start
    created_at  timestamptz NOT NULL DEFAULT now(),
    updated_at  timestamptz NOT NULL DEFAULT now(),
    UNIQUE (version_id, code)
);

CREATE TABLE field_defs (
    id            bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    form_id       bigint      NOT NULL REFERENCES form_defs (id),
    key           text        NOT NULL,               -- stable, unique in the form
    label         text        NOT NULL,
    type          text        NOT NULL CHECK (type IN (
                      'number', 'calc', 'text', 'alnum', 'date', 'time', 'duration',
                      'dropdown', 'lookup', 'ok_notok', 'yes_no', 'auto_number', 'signature')),
    part          text        NOT NULL DEFAULT 'header' CHECK (part IN ('header', 'table', 'matrix')),
    section       text        NOT NULL DEFAULT '',    -- optional group label, e.g. "Baskets Condition"
    unit          text        NOT NULL DEFAULT '',
    required      boolean     NOT NULL DEFAULT false,
    min_value     numeric,
    max_value     numeric,
    options       jsonb       NOT NULL DEFAULT '[]',  -- dropdown values: ["Hard", "Annealed"]
    master_ref    text        NOT NULL DEFAULT '',    -- lookup: machines | shifts | employees | list:<code>
    default_value text        NOT NULL DEFAULT '',
    formula       text        NOT NULL DEFAULT '',    -- calc / duration, e.g. duration(from, to)
    auto_fill     text        NOT NULL DEFAULT '' CHECK (auto_fill IN ('', 'machine', 'shift', 'date', 'operator')),
    read_only     boolean     NOT NULL DEFAULT false,
    show_total    boolean     NOT NULL DEFAULT false, -- table / matrix: show the column sum
    report_tag    text        NOT NULL DEFAULT '',
    sort_order    int         NOT NULL DEFAULT 0,
    created_at    timestamptz NOT NULL DEFAULT now(),
    updated_at    timestamptz NOT NULL DEFAULT now(),
    UNIQUE (form_id, key)
);

-- Change log on definitions.
CREATE TABLE def_log (
    id          bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    logsheet_id bigint      NOT NULL REFERENCES logsheets (id),
    version_id  bigint      REFERENCES logsheet_versions (id),
    action      text        NOT NULL,
    detail      jsonb       NOT NULL DEFAULT '{}',
    user_id     bigint      REFERENCES users (id),
    at          timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX def_log_logsheet_idx ON def_log (logsheet_id, at);

-- +goose Down
DROP TABLE def_log;
DROP TABLE field_defs;
DROP TABLE form_defs;
DROP TABLE logsheet_versions;
DROP TABLE logsheet_machines;
DROP TABLE logsheets;
