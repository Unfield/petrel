-- Calendars subscribed to by address (iCalendar feeds), read-only.
CREATE TABLE calendar_feeds (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	user_id INTEGER NOT NULL,
	url TEXT NOT NULL,
	name TEXT NOT NULL,
	color TEXT NOT NULL,
	created_at INTEGER NOT NULL,
	UNIQUE (user_id, url)
);

-- +down
DROP TABLE calendar_feeds;
