-- Messages to send later. The message is built when it's scheduled, with
-- its attachments, since uploads go after a day; draft is the same message
-- unsealed (no OpenPGP), to put back in Drafts when the send is cancelled.
CREATE TABLE scheduled_sends (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	user_id INTEGER NOT NULL,
	account_id INTEGER NOT NULL,
	send_at INTEGER NOT NULL,
	message TEXT NOT NULL,
	draft TEXT NOT NULL,
	reply_to TEXT NOT NULL DEFAULT '',
	subject TEXT NOT NULL DEFAULT '',
	recipients TEXT NOT NULL DEFAULT '',
	attempts INTEGER NOT NULL DEFAULT 0,
	error TEXT NOT NULL DEFAULT '',
	created_at INTEGER NOT NULL
);
CREATE INDEX scheduled_sends_due ON scheduled_sends (send_at);
CREATE INDEX scheduled_sends_user ON scheduled_sends (user_id);
