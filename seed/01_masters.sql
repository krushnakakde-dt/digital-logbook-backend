-- Master data: the 5 plants from the Field Dictionary, and the LDC (UCAB) masters for the pilot.
-- Safe to run again: every insert skips rows that already exist.
-- No real people's names. Machines are placeholders (2 per process); rename them in pgAdmin.
-- Lists marked "Sample values" have no values in the source files; replace them in pgAdmin.

INSERT INTO plants (code, name) VALUES
    ('LDC',  'UCAB Plant (LDC)'),
    ('GOA',  'GCAB Plant (Goa)'),
    ('UOF',  'UOF Plant'),
    ('UHVC', 'UHVC Plant'),
    ('JFTC', 'JFTC Plant')
ON CONFLICT (code) DO NOTHING;

-- Machines -------------------------------------------------------------------
INSERT INTO machines (plant_id, code, name, process, make)
SELECT p.id, m.code, m.name, m.process, m.make
FROM plants p,
     (VALUES ('RBD-1', 'Rod Breakdown 1',      'RBD', ''),
             ('RBD-2', 'Rod Breakdown 2',      'RBD', ''),
             ('MWD-1', 'Multi Wire Drawing 1', 'MWD', 'Niehoff'),
             ('MWD-2', 'Multi Wire Drawing 2', 'MWD', 'Niehoff'),
             ('BUN-1', 'Bunching 1',           'BUN', ''),
             ('BUN-2', 'Bunching 2',           'BUN', ''),
             ('INS-1', 'Insulation 1',         'INS', ''),
             ('INS-2', 'Insulation 2',         'INS', ''),
             ('COI-1', 'Coiling 1',            'COI', ''),
             ('COI-2', 'Coiling 2',            'COI', '')) AS m(code, name, process, make)
WHERE p.code = 'LDC'
ON CONFLICT (plant_id, code) DO NOTHING;

-- Shifts: fixed at 3 per plant for now (no shifts screen). Change times here or in pgAdmin.
INSERT INTO shifts (plant_id, code, name, start_time, end_time, sort_order)
SELECT p.id, s.code, s.name, s.start_time::time, s.end_time::time, s.sort_order
FROM plants p,
     (VALUES ('1', 'Shift 1', '06:00', '14:00', 1),
             ('2', 'Shift 2', '14:00', '22:00', 2),
             ('3', 'Shift 3', '22:00', '06:00', 3)) AS s(code, name, start_time, end_time, sort_order)
ON CONFLICT (plant_id, code) DO NOTHING;

-- Sample employees (no real names) -------------------------------------------
INSERT INTO employees (plant_id, code, name, designation)
SELECT p.id, e.code, e.name, e.designation
FROM plants p,
     (VALUES ('E1001', 'Operator 01',   'Operator'),
             ('E1002', 'Operator 02',   'Operator'),
             ('E1003', 'Operator 03',   'Operator'),
             ('E1004', 'Operator 04',   'Operator'),
             ('E1005', 'Operator 05',   'Operator'),
             ('E1006', 'Operator 06',   'Operator'),
             ('E2001', 'Supervisor 01', 'Supervisor'),
             ('E2002', 'Supervisor 02', 'Supervisor')) AS e(code, name, designation)
WHERE p.code = 'LDC'
ON CONFLICT (plant_id, code) DO NOTHING;

-- Lists ----------------------------------------------------------------------
INSERT INTO master_lists (code, name, description) VALUES
    ('downtime_reason', 'Downtime reasons', 'From the LDC logsheets (breakdown / idle time rows).'),
    ('cu_temper',       'Copper hard / annealed', 'From the LDC RBD logsheet.'),
    ('colour',          'Colours',          'Sample values. Replace in pgAdmin.'),
    ('scrap_reason',    'Scrap reasons',    'Sample values. Replace in pgAdmin.'),
    ('cable_type',      'Cable types',      'Sample values. Replace in pgAdmin.'),
    ('customer',        'Customers',        'Sample values. Replace in pgAdmin.'),
    ('idle_slot',       'Idle slots',       'Sample values. Replace in pgAdmin.')
ON CONFLICT (code) DO NOTHING;

-- Items for all plants (plant_id NULL).
INSERT INTO master_items (list_id, plant_id, code, label, sort_order)
SELECT l.id, NULL, i.code, i.label, i.sort_order
FROM master_lists l
JOIN (VALUES
    ('downtime_reason', 'NO_PLAN',     'No Plan',                1),
    ('downtime_reason', 'NO_FEED',     'No Feed',                2),
    ('downtime_reason', 'NO_OPERATOR', 'No Operator',            3),
    ('downtime_reason', 'NO_POWER',    'No Power',               4),
    ('downtime_reason', 'MECH_MAINT',  'Mech Maintenance',       5),
    ('downtime_reason', 'ELEC_MAINT',  'Electrical Maintenance', 6),
    ('downtime_reason', 'SERVICE',     'Service',                7),
    ('downtime_reason', 'SIZE_CHANGE', 'Size Change',            8),
    ('downtime_reason', 'OTHERS',      'Others',                 9),
    ('cu_temper',       'HARD',        'Hard',                   1),
    ('cu_temper',       'ANNEALED',    'Annealed',               2),
    ('colour',          'RED',         'Red',                    1),
    ('colour',          'BLACK',       'Black',                  2),
    ('colour',          'BLUE',        'Blue',                   3),
    ('colour',          'YELLOW',      'Yellow',                 4),
    ('colour',          'GREEN',       'Green',                  5),
    ('colour',          'WHITE',       'White',                  6),
    ('colour',          'GREY',        'Grey',                   7),
    ('colour',          'NATURAL',     'Natural',                8),
    ('scrap_reason',    'WIRE_BREAK',  'Wire break',             1),
    ('scrap_reason',    'SIZE_VAR',    'Size variation',         2),
    ('scrap_reason',    'SURFACE',     'Surface defect',         3),
    ('scrap_reason',    'STARTUP',     'Start-up scrap',         4),
    ('scrap_reason',    'OTHERS',      'Others',                 5),
    ('cable_type',      'FR',          'FR',                     1),
    ('cable_type',      'FRLSH',       'FR-LSH',                 2),
    ('cable_type',      'HFFR',        'HFFR',                   3),
    ('customer',        'CUST_A',      'Sample Customer A',      1),
    ('customer',        'CUST_B',      'Sample Customer B',      2),
    ('idle_slot',       'PLANNED',     'Planned idle',           1),
    ('idle_slot',       'UNPLANNED',   'Unplanned idle',         2)
) AS i(list_code, code, label, sort_order) ON i.list_code = l.code
ON CONFLICT DO NOTHING;
