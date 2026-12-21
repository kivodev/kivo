-- A player can replace the progress it read or the progress it last saved.
ALTER TABLE user_state ADD COLUMN progress_revision INTEGER NOT NULL DEFAULT 0;
UPDATE user_state SET progress_revision = 1 WHERE played OR last_played_at IS NOT NULL;
ALTER TABLE play_event ADD COLUMN progress_revision INTEGER NOT NULL DEFAULT 0;
