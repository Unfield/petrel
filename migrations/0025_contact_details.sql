-- What else is known about someone: further phone numbers (one a line),
-- what they do, where they live or work, and their website.
ALTER TABLE contacts ADD COLUMN phones TEXT NOT NULL DEFAULT '';
ALTER TABLE contacts ADD COLUMN title TEXT NOT NULL DEFAULT '';
ALTER TABLE contacts ADD COLUMN address TEXT NOT NULL DEFAULT '';
ALTER TABLE contacts ADD COLUMN website TEXT NOT NULL DEFAULT '';

-- +down
ALTER TABLE contacts DROP COLUMN phones;
ALTER TABLE contacts DROP COLUMN title;
ALTER TABLE contacts DROP COLUMN address;
ALTER TABLE contacts DROP COLUMN website;
