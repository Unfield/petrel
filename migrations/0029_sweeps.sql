-- Sweeps that go on, as Outlook's: of a sender's mail in the inbox, only the
-- newest stays (keep = 'newest'), or what is younger than some days ('old').
CREATE TABLE sweeps (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	user_id INTEGER NOT NULL,
	account_id INTEGER NOT NULL,
	email TEXT NOT NULL,
	name TEXT NOT NULL,
	keep TEXT NOT NULL,
	days INTEGER NOT NULL,
	action TEXT NOT NULL,
	created_at INTEGER NOT NULL,
	UNIQUE (user_id, account_id, email)
);

-- +down
DROP TABLE sweeps;
