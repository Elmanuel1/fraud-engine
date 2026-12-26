-- The engine reads versions, adds them and records decisions. It cannot delete one, edit its settings or change the table.
GRANT SELECT, INSERT ON settings_versions TO ${engine_role};
GRANT UPDATE (status, decided_by, decided_at) ON settings_versions TO ${engine_role};
