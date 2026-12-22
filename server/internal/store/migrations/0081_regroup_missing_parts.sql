-- catalog -------------------------------------------------------------------
-- A version is grouped from the files present. Present files in no version,
-- or in a version with a gone part, are identified again so their folders
-- are grouped anew.
UPDATE media_file SET identified = NULL
WHERE status = 'present' AND (version_id IS NULL
  OR EXISTS (SELECT 1 FROM media_file g WHERE g.version_id = media_file.version_id AND g.status = 'gone'));

-- userstate -----------------------------------------------------------------
-- EmptyWorks checks for saved preferences by work.
CREATE INDEX track_choice_series ON track_choice (series_id);
