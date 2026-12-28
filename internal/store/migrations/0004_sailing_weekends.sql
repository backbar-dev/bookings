-- The four offered dates now belong to a visit. Keep every existing plan
-- on its original weekend, including cancelled plans and older attempts.
CREATE TABLE sailing_plans (
    id          INTEGER PRIMARY KEY,
    owner_email TEXT NOT NULL CHECK (length(owner_email) BETWEEN 3 AND 254),
    day         TEXT NOT NULL CHECK (date(day, '+0 days') IS day AND strftime('%w', day) IN ('0', '6')),
    session     TEXT NOT NULL CHECK (session IN ('Morning', 'Afternoon')),
    purpose     TEXT NOT NULL CHECK (length(purpose) BETWEEN 1 AND 120),
    status      TEXT NOT NULL CHECK (status IN ('active', 'cancelled')),
    revision    INTEGER NOT NULL CHECK (revision > 0),
    created_at  TEXT NOT NULL,
    updated_at  TEXT NOT NULL,
    attempt     TEXT
);

INSERT INTO sailing_plans (id, owner_email, day, session, purpose, status, revision, created_at, updated_at, attempt)
SELECT id, owner_email, day, session, purpose, status, revision, created_at, updated_at, attempt FROM bookings;

DROP TABLE bookings;
ALTER TABLE sailing_plans RENAME TO bookings;
CREATE INDEX bookings_owner_history ON bookings(owner_email, id DESC);
CREATE UNIQUE INDEX bookings_by_attempt ON bookings(owner_email, attempt);
