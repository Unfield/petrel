-- One row for each message sent from a browser, by the key it gave it. A
-- browser that lost its connection before the answer asks again with the
-- same key, and the message isn't sent twice. copies is 0 while it's sent.
CREATE TABLE sent_keys (
	user_id INTEGER NOT NULL,
	key TEXT NOT NULL,
	copies INTEGER NOT NULL DEFAULT 0,
	at INTEGER NOT NULL,
	PRIMARY KEY (user_id, key)
);

-- +down
DROP TABLE sent_keys;
