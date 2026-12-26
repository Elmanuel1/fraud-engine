-- The engine reads and adds rows. It can correct a customer's type and birth date, and fill in the answer to a review.
-- It cannot delete a row, edit anything else or change a table.
GRANT SELECT, INSERT ON customers, customer_events, payments, warning_signs, reviews, doubted_payments TO ${engine_role};
GRANT UPDATE (customer_type, born_on) ON customers TO ${engine_role};
GRANT UPDATE (verdict, decided_by, decided_at, note, last_sign_id) ON reviews TO ${engine_role};
