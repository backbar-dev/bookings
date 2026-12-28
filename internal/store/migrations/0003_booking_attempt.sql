-- Rows saved by the original preview have no attempt key. Keeping them and
-- allowing NULL lets that version continue writing during an update.
ALTER TABLE bookings ADD COLUMN attempt TEXT;
CREATE UNIQUE INDEX bookings_by_attempt ON bookings(owner_email, attempt);
