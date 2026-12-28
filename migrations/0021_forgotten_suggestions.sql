-- Learned addresses the user doesn't want suggested, until they write to
-- them again.
ALTER TABLE contacts ADD COLUMN hidden INTEGER NOT NULL DEFAULT 0;
