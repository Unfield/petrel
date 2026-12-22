-- Read receipts asked for by received messages (Disposition-Notification-To):
-- answered (sent) or ignored, so Petrel asks only once.
CREATE TABLE read_receipts (
	user_id INTEGER NOT NULL,
	account_id INTEGER NOT NULL,
	message_id TEXT NOT NULL,
	sent INTEGER NOT NULL,
	created_at INTEGER NOT NULL,
	PRIMARY KEY (user_id, account_id, message_id)
);

-- +down
DROP TABLE read_receipts;
