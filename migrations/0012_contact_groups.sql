-- Contact groups (vCard CATEGORIES), kept as ",Team,Family," so a group
-- matches with LIKE '%,name,%'.
ALTER TABLE contacts ADD COLUMN groups TEXT NOT NULL DEFAULT '';

-- +down
ALTER TABLE contacts DROP COLUMN groups;
