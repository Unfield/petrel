-- My answers to invitations that came by mail, so the reader shows the
-- answer given, not the one the invitation was sent with.
CREATE TABLE invite_answers (
	user_id INTEGER NOT NULL,
	account_id INTEGER NOT NULL,
	message_id TEXT NOT NULL,
	status TEXT NOT NULL,
	created_at INTEGER NOT NULL,
	PRIMARY KEY (user_id, account_id, message_id)
);

-- +down
DROP TABLE invite_answers;
