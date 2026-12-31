-- The last copy saved of each draft, by the key its window gave it. Each save
-- makes a new copy in place of the last; a browser that never got the answer
-- to one doesn't know that copy, and would leave it behind as a second draft.
CREATE TABLE draft_keys (
	user_id INTEGER NOT NULL,
	key TEXT NOT NULL,
	account_id INTEGER NOT NULL,
	draft_id TEXT NOT NULL,
	at INTEGER NOT NULL,
	PRIMARY KEY (user_id, key)
);

-- +down
DROP TABLE draft_keys;
