-- Text the user keeps to insert while writing: canned replies, signatures
-- of a kind, standard answers.
CREATE TABLE templates (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	user_id INTEGER NOT NULL,
	name TEXT NOT NULL,
	subject TEXT NOT NULL DEFAULT '',
	html TEXT NOT NULL,
	created_at INTEGER NOT NULL
);
CREATE INDEX templates_user ON templates (user_id, name);
