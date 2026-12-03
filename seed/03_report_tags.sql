-- Report tags for the production fields of the published LDC logsheets.
-- Safe to run again. It sets metadata only; it does not change the form shape.
UPDATE field_defs d SET report_tag = t.tag
  FROM (VALUES
    ('LDC-RBD', 'F04', 'production_qty_kg',   'production_qty'),
    ('LDC-RBD', 'F04', 'size_mm',             'production_size'),
    ('LDC-RBD', 'F04', 'production_hrs',      'production_hours'),
    ('LDC-MWD', 'F05', 'production_qty_kg',   'production_qty'),
    ('LDC-MWD', 'F05', 'size_mm',             'production_size'),
    ('LDC-MWD', 'F05', 'production_hrs',      'production_hours'),
    ('LDC-BUN', 'F04', 'production_qty_km',   'production_qty'),
    ('LDC-BUN', 'F04', 'die_size',            'production_size'),
    ('LDC-BUN', 'F04', 'production_hrs',      'production_hours'),
    -- F02 Production Details: the output side (wire weight, coil weight, take-up length).
    ('LDC-RBD', 'F02', 'weight_kg',           'production_qty'),
    ('LDC-RBD', 'F02', 'size_mm',             'production_size'),
    ('LDC-MWD', 'F02', 'kgs',                 'production_qty'),
    ('LDC-MWD', 'F02', 'size_mm',             'production_size'),
    ('LDC-BUN', 'F02', 'tu_kms',              'production_qty'),
    ('LDC-BUN', 'F02', 'tu_size_mm',          'production_size'),
    -- Downtime: the matrix row label is the reason; the Hrs of every slot are added up.
    ('LDC-BUN', 'F03', 'hours_1',             'downtime_hours'),
    ('LDC-BUN', 'F03', 'hours_2',             'downtime_hours'),
    ('LDC-MWD', 'F03', 'hours_1',             'downtime_hours'),
    ('LDC-MWD', 'F03', 'hours_2',             'downtime_hours'),
    ('LDC-RBD', 'F03', 'hours',               'downtime_hours'),
    ('LDC-COI', 'F04', 'hours_1',             'downtime_hours'),
    ('LDC-COI', 'F04', 'hours_2',             'downtime_hours'),
    ('LDC-INS', 'F09', 'hours_1',             'downtime_hours'),
    ('LDC-INS', 'F09', 'hours_2',             'downtime_hours'),
    -- Scrap: weight and reason.
    ('LDC-BUN', 'F05', 'qty_kg',              'scrap_qty'),
    ('LDC-BUN', 'F05', 'scrap_reason',        'scrap_type'),
    ('LDC-MWD', 'F04', 'qty_kg',              'scrap_qty'),
    ('LDC-MWD', 'F04', 'scrap_reason',        'scrap_type'),
    ('LDC-COI', 'F05', 'auto_cable_scrap_kg', 'scrap_qty'),
    ('LDC-COI', 'F05', 'scrap_reason',        'scrap_type'),
    ('LDC-INS', 'F04', 'conductor_kg',        'scrap_qty'),
    ('LDC-INS', 'F04', 'pvc_kg',              'scrap_qty'),
    ('LDC-INS', 'F04', 'mix_copper_kg',       'scrap_qty'),
    ('LDC-INS', 'F04', 'scrap_code',          'scrap_type')
  ) AS t(logsheet, form, key, tag)
  JOIN logsheets l ON l.code = t.logsheet
  JOIN logsheet_versions v ON v.logsheet_id = l.id AND v.status = 'published'
  JOIN form_defs f ON f.version_id = v.id AND f.code = t.form
 WHERE d.form_id = f.id AND d.key = t.key AND d.report_tag = '';
