-- Muted conversations: new messages in them skip the inbox (Gmail's Mute).
CREATE TABLE muted_threads (
	user_id INTEGER NOT NULL,
	account_id INTEGER NOT NULL,
	thread_id TEXT NOT NULL,
	created_at INTEGER NOT NULL,
	PRIMARY KEY (user_id, account_id, thread_id)
);

-- +down
DROP TABLE muted_threads;
