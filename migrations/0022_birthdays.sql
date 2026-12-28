-- When a contact was born: 1990-05-12, or --05-12 without the year.
ALTER TABLE contacts ADD COLUMN birthday TEXT NOT NULL DEFAULT '';
