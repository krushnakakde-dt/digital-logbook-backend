-- +goose Up
-- Report tables. They are filled when an entry is submitted and cleared when it is
-- reopened or voided, so reports are plain SQL. Fields get here through their report_tag.

CREATE TABLE rpt_production (
    id          bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    entry_id    bigint       NOT NULL REFERENCES entries (id),
    logsheet_id bigint       NOT NULL REFERENCES logsheets (id),
    plant_id    bigint       NOT NULL REFERENCES plants (id),
    machine_id  bigint       NOT NULL REFERENCES machines (id),
    shift_id    bigint       NOT NULL REFERENCES shifts (id),
    entry_date  date         NOT NULL,
    operator    text         NOT NULL DEFAULT '',
    size        text         NOT NULL DEFAULT '',
    quantity    numeric      NOT NULL,
    hours       numeric,
    unit        text         NOT NULL DEFAULT ''
);
CREATE INDEX rpt_production_entry_idx ON rpt_production (entry_id);
CREATE INDEX rpt_production_day_idx   ON rpt_production (plant_id, entry_date);

CREATE TABLE rpt_downtime (
    id          bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    entry_id    bigint       NOT NULL REFERENCES entries (id),
    logsheet_id bigint       NOT NULL REFERENCES logsheets (id),
    plant_id    bigint       NOT NULL REFERENCES plants (id),
    machine_id  bigint       NOT NULL REFERENCES machines (id),
    shift_id    bigint       NOT NULL REFERENCES shifts (id),
    entry_date  date         NOT NULL,
    operator    text         NOT NULL DEFAULT '',
    reason      text         NOT NULL,
    hours       numeric      NOT NULL
);
CREATE INDEX rpt_downtime_entry_idx ON rpt_downtime (entry_id);
CREATE INDEX rpt_downtime_day_idx   ON rpt_downtime (plant_id, entry_date);

CREATE TABLE rpt_scrap (
    id          bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    entry_id    bigint       NOT NULL REFERENCES entries (id),
    logsheet_id bigint       NOT NULL REFERENCES logsheets (id),
    plant_id    bigint       NOT NULL REFERENCES plants (id),
    machine_id  bigint       NOT NULL REFERENCES machines (id),
    shift_id    bigint       NOT NULL REFERENCES shifts (id),
    entry_date  date         NOT NULL,
    operator    text         NOT NULL DEFAULT '',
    scrap_type  text         NOT NULL,
    quantity    numeric      NOT NULL,
    unit        text         NOT NULL DEFAULT ''
);
CREATE INDEX rpt_scrap_entry_idx ON rpt_scrap (entry_id);
CREATE INDEX rpt_scrap_day_idx   ON rpt_scrap (plant_id, entry_date);

CREATE TABLE rpt_readings (
    id          bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    entry_id    bigint       NOT NULL REFERENCES entries (id),
    logsheet_id bigint       NOT NULL REFERENCES logsheets (id),
    plant_id    bigint       NOT NULL REFERENCES plants (id),
    machine_id  bigint       NOT NULL REFERENCES machines (id),
    shift_id    bigint       NOT NULL REFERENCES shifts (id),
    entry_date  date         NOT NULL,
    parameter   text         NOT NULL,   -- the field label, with its section when it has one
    row_label   text         NOT NULL DEFAULT '',
    value       numeric      NOT NULL,
    min_value   numeric,
    max_value   numeric,
    unit        text         NOT NULL DEFAULT ''
);
CREATE INDEX rpt_readings_entry_idx ON rpt_readings (entry_id);
CREATE INDEX rpt_readings_day_idx   ON rpt_readings (machine_id, parameter, entry_date);

-- +goose Down
DROP TABLE rpt_readings;
DROP TABLE rpt_scrap;
DROP TABLE rpt_downtime;
DROP TABLE rpt_production;
