-- "Remind me if there's no reply": a sent message (by its Message-ID)
-- waits until due_at; then Petrel looks for a reply in its thread, and
-- without one shows it to follow up (due = 1).
CREATE TABLE follow_ups (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	user_id INTEGER NOT NULL,
	account_id INTEGER NOT NULL,
	message_id TEXT NOT NULL,
	subject TEXT NOT NULL DEFAULT '',
	recipients TEXT NOT NULL DEFAULT '',
	sent_at INTEGER NOT NULL,
	due_at INTEGER NOT NULL,
	due INTEGER NOT NULL DEFAULT 0,
	sent_id TEXT NOT NULL DEFAULT '',
	created_at INTEGER NOT NULL
);
CREATE INDEX follow_ups_due ON follow_ups (due, due_at);
CREATE INDEX follow_ups_user ON follow_ups (user_id);

-- +down
DROP TABLE follow_ups;
