-- A sign-in's OAuth grant, once per user: keel's tokens reach all of a
-- user's mailboxes, and keel rotates the refresh token at every use, so the
-- mailboxes share one copy instead of keeping their own.
CREATE TABLE oauth_grants (
	user_id INTEGER NOT NULL,
	provider TEXT NOT NULL,
	-- The access and refresh tokens as JSON, encrypted with AES-GCM.
	secret BLOB NOT NULL,
	-- The mailbox IDs (mbx) the last access token was for, as JSON, to
	-- notice mailboxes added or removed in keel.
	mailboxes TEXT NOT NULL DEFAULT '[]',
	updated_at INTEGER NOT NULL,
	PRIMARY KEY (user_id, provider)
);

-- +down
DROP TABLE oauth_grants;
