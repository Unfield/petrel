-- Signatures besides those of the addresses, by name, to pick while writing.
CREATE TABLE signatures (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	user_id INTEGER NOT NULL,
	name TEXT NOT NULL,
	html TEXT NOT NULL,
	created_at INTEGER NOT NULL
);
CREATE INDEX signatures_user ON signatures (user_id, name);
