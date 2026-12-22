-- userstate -----------------------------------------------------------------
-- Books already store the exact listening position. A finish resets it to
-- zero, even when the user has listened to the book more than once.
UPDATE user_state SET resumable = 1
WHERE NOT resumable AND position_ms > 0
  AND work_id IN (SELECT id FROM work WHERE kind = 'book');
