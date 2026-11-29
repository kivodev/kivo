-- scan -----------------------------------------------------------------------
-- Probing reads an E-AC-3 track's samples per frame, so each probed file
-- with one is made due a probe, which the next scan does. Its tracks keep
-- their IDs, and it isn't identified again.
UPDATE media_file SET probed = NULL
WHERE probed IS NOT NULL AND probe_error IS NULL
  AND EXISTS (SELECT 1 FROM media_track t
    WHERE t.file_id = media_file.id AND t.source = 'embedded' AND t.type = 'audio' AND t.codec = 'eac3');
