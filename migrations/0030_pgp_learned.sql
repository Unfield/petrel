-- Keys that came with mail, or were looked up, were kept for every address
-- they name, also ones that aren't their owner's. Which of them belong can't
-- be told any more. They come back by themselves, now for the right address
-- only: with the sender's next message, or when writing to them.
DELETE FROM pgp_public WHERE source IN ('autocrypt', 'wkd');

-- +down
SELECT 1;
