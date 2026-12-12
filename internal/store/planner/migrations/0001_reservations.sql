CREATE TABLE reservations (
    id TEXT PRIMARY KEY,
    owner_email TEXT NOT NULL,
    resource TEXT NOT NULL,
    starts TEXT NOT NULL,
    ends TEXT NOT NULL CHECK (ends > starts)
);
CREATE INDEX reservations_window ON reservations(resource, starts, ends);
CREATE TRIGGER prevent_overlap BEFORE INSERT ON reservations
WHEN EXISTS (SELECT 1 FROM reservations WHERE resource = NEW.resource AND starts < NEW.ends AND ends > NEW.starts)
BEGIN SELECT RAISE(ABORT, 'occupied'); END;
CREATE TRIGGER prevent_changes BEFORE UPDATE ON reservations
BEGIN SELECT RAISE(ABORT, 'reservations cannot be moved'); END;
