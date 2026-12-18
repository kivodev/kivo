-- name: GetState :one
SELECT * FROM user_state WHERE user_id = @user_id AND work_id = @work_id;

-- name: StatesOfWork :many
SELECT * FROM user_state WHERE work_id = @work_id;

-- name: SaveProgress :exec
-- Count the first finish even if another play has since saved a newer
-- position. Only the latest play controls the resume point and version.
INSERT INTO user_state (user_id, work_id, played, play_count, position_ms, resumable, version_id, last_played_at, updated_at)
VALUES (@user_id, @work_id, @count_play, @count_play, @position_ms, @resumable, @version_id, CAST(@at AS INTEGER), @at)
ON CONFLICT (user_id, work_id) DO UPDATE SET
  played = played OR excluded.played, play_count = play_count + excluded.play_count,
  position_ms = CASE WHEN excluded.last_played_at >= coalesce(last_played_at, 0) THEN excluded.position_ms ELSE position_ms END,
  resumable = CASE WHEN excluded.last_played_at >= coalesce(last_played_at, 0) THEN excluded.resumable ELSE resumable END,
  version_id = CASE WHEN excluded.last_played_at >= coalesce(last_played_at, 0) THEN excluded.version_id ELSE version_id END,
  last_played_at = max(coalesce(last_played_at, 0), excluded.last_played_at),
  updated_at = max(updated_at, excluded.updated_at)
WHERE excluded.played OR excluded.updated_at >= user_state.updated_at;

-- name: SetPlayed :exec
-- Mark played or unplayed by hand. Marking played counts a play if there was none.
INSERT INTO user_state (user_id, work_id, played, play_count, position_ms, resumable, updated_at)
VALUES (@user_id, @work_id, @played, @played, 0, 0, @at)
ON CONFLICT (user_id, work_id) DO UPDATE SET
  played = excluded.played, position_ms = 0, resumable = 0, updated_at = excluded.updated_at,
  play_count = CASE WHEN excluded.played AND play_count = 0 THEN 1 ELSE play_count END;

-- name: RemoveFromContinue :exec
-- Leaves updated_at alone, so an offline position from before the removal
-- still applies.
INSERT INTO user_state (user_id, work_id, continue_removed_at, updated_at) VALUES (@user_id, @work_id, CAST(@at AS INTEGER), @at)
ON CONFLICT (user_id, work_id) DO UPDATE SET continue_removed_at = excluded.continue_removed_at;

-- name: PutState :exec
-- Write a whole row, for merging works.
INSERT INTO user_state (user_id, work_id, played, play_count, position_ms, resumable, version_id, rating, last_played_at, updated_at)
VALUES (@user_id, @work_id, @played, @play_count, @position_ms, @resumable, @version_id, @rating, @last_played_at, @updated_at)
ON CONFLICT (user_id, work_id) DO UPDATE SET
  played = excluded.played, play_count = excluded.play_count, position_ms = excluded.position_ms,
  resumable = excluded.resumable, version_id = excluded.version_id, rating = excluded.rating,
  last_played_at = excluded.last_played_at, updated_at = excluded.updated_at;

-- name: DeleteStates :exec
DELETE FROM user_state WHERE work_id = @work_id;

-- name: Episodes :many
-- The episodes under a series or season, or the work itself otherwise.
WITH RECURSIVE sub (id, kind) AS (
  SELECT w.id, w.kind FROM work w WHERE w.id = @work_id
  UNION ALL
  SELECT w.id, w.kind FROM work w JOIN sub ON w.parent_id = sub.id WHERE w.kind IN ('season', 'episode')
)
SELECT id FROM sub WHERE kind NOT IN ('series', 'season');

-- name: InsertEvent :exec
INSERT INTO play_event (id, user_id, work_id, version_id, play_id, started_at, ended_at, position_ms, completed)
VALUES (@id, @user_id, @work_id, @version_id, @play_id, @started_at, @ended_at, @position_ms, @completed)
-- A play's later reports continue its event.
ON CONFLICT (play_id, work_id) DO UPDATE SET
  ended_at = excluded.ended_at, position_ms = excluded.position_ms, completed = completed OR excluded.completed;

-- name: PlayEvent :one
-- A play's event for a work: when its latest report written was, and whether
-- it finished the work.
SELECT ended_at, completed FROM play_event WHERE play_id = @play_id AND work_id = @work_id;

-- name: MergeEvents :exec
-- Each play the two works share keeps the later end and its position, and
-- counts as completed if either did. Every row selected is a play already
-- on into, so it updates that event and its new id is never stored.
INSERT INTO play_event (id, user_id, work_id, version_id, play_id, started_at, ended_at, position_ms, completed)
SELECT randomblob(16), f.user_id, t.work_id, f.version_id, f.play_id, f.started_at, f.ended_at, f.position_ms, f.completed
FROM play_event AS f JOIN play_event AS t ON t.play_id = f.play_id AND t.work_id = @into
WHERE f.work_id = @from
ON CONFLICT (play_id, work_id) DO UPDATE SET
  ended_at = max(ended_at, excluded.ended_at),
  position_ms = CASE WHEN excluded.ended_at > ended_at THEN excluded.position_ms ELSE position_ms END,
  completed = completed OR excluded.completed;

-- name: DeleteCollidingEvents :exec
DELETE FROM play_event
WHERE play_event.work_id = @from
  AND play_event.play_id IN (SELECT g.play_id FROM play_event AS g WHERE g.work_id = @into);

-- name: MoveEvents :exec
UPDATE play_event SET work_id = @into WHERE work_id = @from;

-- name: CollidingVersionEvents :many
SELECT f.user_id, f.completed AS from_completed, t.completed AS into_completed
FROM play_event f
JOIN play_event t ON t.play_id = f.play_id AND t.work_id = @into
WHERE f.work_id = @from AND f.version_id = @version_id;

-- name: MergeVersionEvents :exec
-- As MergeEvents, for the plays of one version.
INSERT INTO play_event (id, user_id, work_id, version_id, play_id, started_at, ended_at, position_ms, completed)
SELECT randomblob(16), f.user_id, t.work_id, f.version_id, f.play_id, f.started_at, f.ended_at, f.position_ms, f.completed
FROM play_event AS f JOIN play_event AS t ON t.play_id = f.play_id AND t.work_id = @into
WHERE f.work_id = @from AND f.version_id = @version_id
ON CONFLICT (play_id, work_id) DO UPDATE SET
  ended_at = max(ended_at, excluded.ended_at),
  position_ms = CASE WHEN excluded.ended_at > ended_at THEN excluded.position_ms ELSE position_ms END,
  completed = completed OR excluded.completed;

-- name: DeleteCollidingVersionEvents :exec
DELETE FROM play_event
WHERE play_event.work_id = @from AND play_event.version_id = @version_id
  AND play_event.play_id IN (SELECT g.play_id FROM play_event AS g WHERE g.work_id = @into);

-- name: MoveVersionEvents :many
-- A version's own plays follow it to the episode it now covers.
UPDATE play_event SET work_id = @into WHERE work_id = @from AND version_id = @version_id
RETURNING user_id, completed;

-- name: CompletedPlays :one
SELECT count(*) FROM play_event WHERE user_id = @user_id AND work_id = @work_id AND completed;

-- name: GetTrackChoice :one
SELECT * FROM track_choice WHERE user_id = @user_id AND series_id = @series_id;

-- name: SetTrackChoice :exec
INSERT INTO track_choice (user_id, series_id, audio_language, subtitle_language, subtitle_kind, updated_at)
VALUES (@user_id, @series_id, @audio_language, @subtitle_language, @subtitle_kind, @updated_at)
ON CONFLICT (user_id, series_id) DO UPDATE SET
  audio_language = excluded.audio_language, subtitle_language = excluded.subtitle_language,
  subtitle_kind = excluded.subtitle_kind, updated_at = excluded.updated_at;

-- name: DeleteTrackChoice :exec
DELETE FROM track_choice WHERE user_id = @user_id AND series_id = @series_id;

-- name: InsertList :exec
INSERT INTO list (id, user_id, name, built_in, query, created_at) VALUES (@id, @user_id, @name, @built_in, @query, @created_at);

-- name: CountLists :one
SELECT count(*) FROM list WHERE user_id = @user_id;

-- name: GetList :one
SELECT id, built_in, query IS NOT NULL AS smart FROM list WHERE id = @id AND user_id = @user_id;

-- name: SetListQuery :exec
UPDATE list SET query = @query WHERE id = @id;

-- name: RenameList :exec
UPDATE list SET name = @name WHERE id = @id;

-- name: SetListSort :exec
UPDATE list SET sort = @sort WHERE id = @id;

-- name: DeleteList :exec
DELETE FROM list WHERE id = @id;

-- name: SmartListsForPersonMerge :many
-- IDs in saved JSON are UUID strings. Only parse lists containing this ID.
SELECT id, query FROM list WHERE query LIKE '%' || CAST(@person AS TEXT) || '%';

-- name: AddToList :exec
-- The work goes first in the list's custom order, before its lowest
-- position. A work already in the list keeps its place.
INSERT INTO list_work (list_id, work_id, added_at, position)
SELECT @list_id, @work_id, @at, coalesce(min(position), 0) - 1 FROM list_work WHERE list_id = @list_id
ON CONFLICT (list_id, work_id) DO NOTHING;

-- name: ListPlaces :many
-- A list's works in its custom order, each with its place.
SELECT work_id, position FROM list_work WHERE list_id = @list_id ORDER BY position, work_id;

-- name: SetListPlace :exec
UPDATE list_work SET position = @position WHERE list_id = @list_id AND work_id = @work_id;

-- name: RemoveFromList :exec
DELETE FROM list_work WHERE list_id = @list_id AND work_id = @work_id;

-- name: MoveListWorks :exec
-- An episode merged into another keeps its places in lists, unless the
-- episode that replaces it is already there.
UPDATE OR IGNORE list_work SET work_id = @into WHERE work_id = @from;

-- name: DeleteWorkFromLists :exec
DELETE FROM list_work WHERE work_id = @work_id;

-- name: UserLists :many
-- Ordered as query's listsOfUser orders them, so default Home layouts match.
SELECT id, built_in FROM list WHERE user_id = @user_id ORDER BY built_in DESC, name COLLATE NOCASE, id;

-- name: HomeRowStates :many
SELECT row_id, position, shown FROM user_home_row WHERE user_id = @user_id;

-- name: DeleteHomeRows :exec
DELETE FROM user_home_row WHERE user_id = @user_id;

-- name: DeleteHomeRow :exec
DELETE FROM user_home_row WHERE user_id = @user_id AND row_id = @row_id;

-- name: InsertHomeRow :exec
INSERT INTO user_home_row (user_id, row_id, position, shown) VALUES (@user_id, @row_id, @position, @shown);

-- name: BookPositions :many
SELECT user_id, position_ms FROM user_state
WHERE work_id = @work_id AND version_id = @version_id AND position_ms > 0;

-- name: PartDurations :many
SELECT id, duration_ms FROM media_file
WHERE id IN (SELECT unhex(value) FROM (SELECT CAST(@files AS TEXT) AS files), json_each(files));

-- name: SetBookPosition :exec
UPDATE user_state SET version_id = @version_id, position_ms = @position_ms, resumable = @resumable
WHERE user_id = @user_id AND work_id = @work_id;
