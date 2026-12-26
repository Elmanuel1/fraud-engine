-- The engine reads paused payments, adds them and records decisions. It cannot delete one or edit why it was paused.
GRANT SELECT, INSERT ON paused_payments TO ${engine_role};
GRANT UPDATE (status, decided_by, decided_at, note) ON paused_payments TO ${engine_role};
