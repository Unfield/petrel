-- Someone's further addresses are rows of their own, naming the address
-- the contact goes by.
ALTER TABLE contacts ADD COLUMN main TEXT NOT NULL DEFAULT '';
