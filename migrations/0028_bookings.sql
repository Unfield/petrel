-- What guests booked on booking pages: with the token, which only the guest
-- is sent, a booking can be moved or cancelled without an account.
CREATE TABLE bookings (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	user_id INTEGER NOT NULL,
	page_id INTEGER NOT NULL,
	token TEXT NOT NULL UNIQUE,
	account_id INTEGER NOT NULL,
	uid TEXT NOT NULL,
	name TEXT NOT NULL,
	email TEXT NOT NULL,
	ends_at INTEGER NOT NULL
);
CREATE INDEX bookings_user ON bookings (user_id);

-- +down
DROP TABLE bookings;
