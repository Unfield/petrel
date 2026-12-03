-- Web Push: this server's VAPID key pair, made on first use, and the
-- devices that asked for notifications of new mail.
CREATE TABLE push_keys (
	id INTEGER PRIMARY KEY CHECK (id = 1),
	public_key TEXT NOT NULL,
	-- The private key, encrypted with AES-GCM.
	private_key TEXT NOT NULL
);

CREATE TABLE push_subscriptions (
	id INTEGER PRIMARY KEY,
	user_id INTEGER NOT NULL,
	-- The push service's URL for this device: a known push service only.
	endpoint TEXT NOT NULL UNIQUE,
	p256dh TEXT NOT NULL,
	auth TEXT NOT NULL,
	-- The language of the notifications' own words: en or de.
	lang TEXT NOT NULL DEFAULT 'en',
	created_at INTEGER NOT NULL
);
CREATE INDEX push_subscriptions_user ON push_subscriptions (user_id);

-- +down
DROP TABLE push_subscriptions;
DROP TABLE push_keys;
