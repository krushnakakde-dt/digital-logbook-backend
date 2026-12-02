-- +goose Up
-- Master data: plants, machines, shifts, employees and generic lists.
-- Entered in pgAdmin or with seed SQL. Shifts can also be edited in the app.
-- Nothing here is deleted; set active = false instead.

CREATE TABLE plants (
    id         bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    code       text        NOT NULL UNIQUE,
    name       text        NOT NULL,
    active     boolean     NOT NULL DEFAULT true,
    created_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE machines (
    id         bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    plant_id   bigint      NOT NULL REFERENCES plants (id),
    code       text        NOT NULL,
    name       text        NOT NULL,
    process    text        NOT NULL DEFAULT '',   -- e.g. RBD, MWD, BUN, INS, COI
    make       text        NOT NULL DEFAULT '',   -- e.g. Niehoff
    active     boolean     NOT NULL DEFAULT true,
    created_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (plant_id, code)
);

CREATE TABLE shifts (
    id         bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    plant_id   bigint      NOT NULL REFERENCES plants (id),
    code       text        NOT NULL,              -- what the logsheet shows: 1, 2, 3
    name       text        NOT NULL,
    start_time time        NOT NULL,
    end_time   time        NOT NULL,              -- may be earlier than start_time: the shift crosses midnight
    sort_order int         NOT NULL DEFAULT 0,
    active     boolean     NOT NULL DEFAULT true,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (plant_id, code),
    CONSTRAINT shifts_not_zero_length CHECK (start_time <> end_time)
);

CREATE TABLE employees (
    id          bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    plant_id    bigint      NOT NULL REFERENCES plants (id),
    code        text        NOT NULL,             -- employee / operator number
    name        text        NOT NULL,
    designation text        NOT NULL DEFAULT '',  -- e.g. Operator, Supervisor
    active      boolean     NOT NULL DEFAULT true,
    created_at  timestamptz NOT NULL DEFAULT now(),
    UNIQUE (plant_id, code)
);

-- A generic list, e.g. downtime_reason, colour, scrap_reason.
CREATE TABLE master_lists (
    id          bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    code        text        NOT NULL UNIQUE,
    name        text        NOT NULL,
    description text        NOT NULL DEFAULT '',
    active      boolean     NOT NULL DEFAULT true,
    created_at  timestamptz NOT NULL DEFAULT now()
);

-- One value of a list. plant_id NULL means the value is for every plant.
CREATE TABLE master_items (
    id         bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    list_id    bigint      NOT NULL REFERENCES master_lists (id),
    plant_id   bigint      REFERENCES plants (id),
    code       text        NOT NULL,
    label      text        NOT NULL,
    sort_order int         NOT NULL DEFAULT 0,
    active     boolean     NOT NULL DEFAULT true,
    created_at timestamptz NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX master_items_code_uq ON master_items (list_id, COALESCE(plant_id, 0), code);

-- Users now point to plants and employees.
ALTER TABLE users
    ADD CONSTRAINT users_plant_fk    FOREIGN KEY (plant_id)    REFERENCES plants (id),
    ADD CONSTRAINT users_employee_fk FOREIGN KEY (employee_id) REFERENCES employees (id);

-- One employee row belongs to at most one user.
CREATE UNIQUE INDEX users_employee_uq ON users (employee_id) WHERE employee_id IS NOT NULL;

-- The machines an operator may fill for. No rows = all machines of the user's plant.
CREATE TABLE user_machines (
    user_id    bigint NOT NULL REFERENCES users (id),
    machine_id bigint NOT NULL REFERENCES machines (id),
    PRIMARY KEY (user_id, machine_id)
);
CREATE INDEX user_machines_machine_idx ON user_machines (machine_id);

-- +goose Down
DROP TABLE user_machines;
DROP INDEX users_employee_uq;
ALTER TABLE users DROP CONSTRAINT users_employee_fk, DROP CONSTRAINT users_plant_fk;
DROP TABLE master_items;
DROP TABLE master_lists;
DROP TABLE employees;
DROP TABLE shifts;
DROP TABLE machines;
DROP TABLE plants;
