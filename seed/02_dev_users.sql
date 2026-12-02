-- Local test users: 1 admin and 3 operators. Not for real use.
-- The passwords are in backend/.env (DEV_ADMIN_PASSWORD, DEV_OPERATOR_PASSWORD, DEV_OPERATOR2_PASSWORD, DEV_OPERATOR3_PASSWORD).
-- Only bcrypt hashes are stored here. Safe to run again.

INSERT INTO users (username, full_name, role, plant_id, employee_id, password_hash)
VALUES ('admin', 'Test Admin', 'admin', NULL, NULL, '$2a$10$Gx0x6mI0SAXseTjHTW2GMe5Xss.p8F0T92Clfp0Tg0b.klqjIvIHa')
ON CONFLICT DO NOTHING;

-- op01: LDC, linked to E1001, may fill RBD-1 and RBD-2 only.
INSERT INTO users (username, full_name, role, plant_id, employee_id, password_hash)
SELECT 'op01', 'Test Operator 01', 'operator', p.id, e.id, '$2a$10$mFYZtD6AYMbAbKbTcejosOVsjnuuDY5n4feE9OD7B0hLhyNb3oFIi'
  FROM plants p JOIN employees e ON e.plant_id = p.id AND e.code = 'E1001'
 WHERE p.code = 'LDC'
ON CONFLICT DO NOTHING;

INSERT INTO user_machines (user_id, machine_id)
SELECT u.id, m.id FROM users u JOIN machines m ON m.code IN ('RBD-1', 'RBD-2')
  JOIN plants p ON p.id = m.plant_id AND p.code = 'LDC'
 WHERE u.username = 'op01'
ON CONFLICT DO NOTHING;

-- op02: LDC, linked to E1002, may fill MWD-1 and MWD-2 only.
INSERT INTO users (username, full_name, role, plant_id, employee_id, password_hash)
SELECT 'op02', 'Test Operator 02', 'operator', p.id, e.id, '$2a$10$B658YrRgecgXaRQe1F75mOApLgPS5yaiw5SXB6BZvhH7LUFdXxoxu'
  FROM plants p JOIN employees e ON e.plant_id = p.id AND e.code = 'E1002'
 WHERE p.code = 'LDC'
ON CONFLICT DO NOTHING;

INSERT INTO user_machines (user_id, machine_id)
SELECT u.id, m.id FROM users u JOIN machines m ON m.code IN ('MWD-1', 'MWD-2')
  JOIN plants p ON p.id = m.plant_id AND p.code = 'LDC'
 WHERE u.username = 'op02'
ON CONFLICT DO NOTHING;

-- op03: LDC, linked to E1003, may fill BUN-1 and BUN-2 only.
INSERT INTO users (username, full_name, role, plant_id, employee_id, password_hash)
SELECT 'op03', 'Test Operator 03', 'operator', p.id, e.id, '$2a$10$9JIvINYxohG5.MU/0y/Efup0uHw/AKfAlaQAWlVlQ7S4kUPsL38B.'
  FROM plants p JOIN employees e ON e.plant_id = p.id AND e.code = 'E1003'
 WHERE p.code = 'LDC'
ON CONFLICT DO NOTHING;

INSERT INTO user_machines (user_id, machine_id)
SELECT u.id, m.id FROM users u JOIN machines m ON m.code IN ('BUN-1', 'BUN-2')
  JOIN plants p ON p.id = m.plant_id AND p.code = 'LDC'
 WHERE u.username = 'op03'
ON CONFLICT DO NOTHING;
