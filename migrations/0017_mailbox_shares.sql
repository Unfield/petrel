-- Mailboxes shared with other people on this Petrel, as Outlook's shared
-- mailboxes and delegates: they read and sort its mail with the owner's
-- connection. send says whether they may send from it: 'none', 'as' (From
-- is the mailbox) or 'behalf' (From is the mailbox, Sender is them). email
-- is who it's shared with, so it reaches them once they first sign in.
CREATE TABLE mailbox_shares (
	account_id INTEGER NOT NULL,
	email TEXT NOT NULL,
	send TEXT NOT NULL DEFAULT 'none' CHECK (send IN ('none', 'as', 'behalf')),
	created_at INTEGER NOT NULL,
	PRIMARY KEY (account_id, email)
);
CREATE INDEX mailbox_shares_email ON mailbox_shares (email);

-- +down
DROP TABLE mailbox_shares;
