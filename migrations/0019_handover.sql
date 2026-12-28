-- For two Petrel processes on one database while a new version takes over
-- from the one before. Migrations have to leave what the version before
-- reads and writes in place: it still serves while they run.

-- What only one process may do at a time, and until when it holds it.
CREATE TABLE leases (
	name TEXT PRIMARY KEY,
	holder TEXT NOT NULL,
	until INTEGER NOT NULL
);

-- The unread messages a user's devices were told of, or that were there
-- before: what came while no process ran is what isn't in it.
CREATE TABLE push_known (
	user_id INTEGER PRIMARY KEY,
	ids TEXT NOT NULL
);

-- Event reminders already sent.
CREATE TABLE push_reminded (
	user_id INTEGER NOT NULL,
	event TEXT NOT NULL,
	at INTEGER NOT NULL,
	PRIMARY KEY (user_id, event)
);

-- When a scheduled message was last taken to be sent; 0 while it waits.
ALTER TABLE scheduled_sends ADD COLUMN claimed_at INTEGER NOT NULL DEFAULT 0;

-- +down
ALTER TABLE scheduled_sends DROP COLUMN claimed_at;
DROP TABLE push_reminded;
DROP TABLE push_known;
DROP TABLE leases;
