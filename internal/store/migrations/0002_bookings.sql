-- A booking is a member's saved choice. This private journey does not
-- publish shared availability or treat these rows as a club calendar.
CREATE TABLE bookings (
    id          INTEGER PRIMARY KEY,
    owner_email TEXT NOT NULL CHECK (length(owner_email) BETWEEN 3 AND 254),
    day         TEXT NOT NULL CHECK (day IN ('2027-01-16', '2027-01-17', '2027-01-23', '2027-01-24')),
    session     TEXT NOT NULL CHECK (session IN ('Morning', 'Afternoon')),
    purpose     TEXT NOT NULL CHECK (length(purpose) BETWEEN 1 AND 120),
    status      TEXT NOT NULL CHECK (status IN ('active', 'cancelled')),
    revision    INTEGER NOT NULL CHECK (revision > 0),
    created_at  TEXT NOT NULL,
    updated_at  TEXT NOT NULL
);

CREATE INDEX bookings_owner_history ON bookings(owner_email, id DESC);
