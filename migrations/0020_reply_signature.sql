-- What answers and forwards end with: the same signature as a new message
-- ('same'), none ('none') or one of their own ('own').
ALTER TABLE identities ADD COLUMN reply_use TEXT NOT NULL DEFAULT 'same';
ALTER TABLE identities ADD COLUMN reply_signature TEXT NOT NULL DEFAULT '';
