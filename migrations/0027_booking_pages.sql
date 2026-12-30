-- Pages where others book a time in the user's calendar. The address (slug)
-- is all it takes to open one; what the page offers is in data, as JSON.
CREATE TABLE booking_pages (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	user_id INTEGER NOT NULL,
	slug TEXT NOT NULL UNIQUE,
	active INTEGER NOT NULL DEFAULT 1,
	data TEXT NOT NULL,
	created_at INTEGER NOT NULL
);
CREATE INDEX booking_pages_user ON booking_pages (user_id);

-- +down
DROP TABLE booking_pages;
