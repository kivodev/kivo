-- Squashed schema baseline at version 78 (v0.4.0+).

CREATE TABLE setting (
  key   TEXT PRIMARY KEY,
  value TEXT NOT NULL -- JSON
) STRICT, WITHOUT ROWID;

CREATE TABLE user (
  id                 BLOB PRIMARY KEY,
  username           TEXT NOT NULL COLLATE NOCASE UNIQUE,
  all_libraries      INTEGER NOT NULL DEFAULT 0 CHECK (all_libraries IN (0, 1)), -- sees every library, present and future
  stream_limit       INTEGER, -- simultaneous streams; NULL is unlimited
  remote_quality_cap INTEGER, -- bits per second for remote sessions; NULL is no cap
  downloads_allowed  INTEGER NOT NULL DEFAULT 1 CHECK (downloads_allowed IN (0, 1)),
  disabled           INTEGER NOT NULL DEFAULT 0 CHECK (disabled IN (0, 1)),
  invited_by         BLOB REFERENCES user (id) ON DELETE SET NULL,
  created_at         INTEGER NOT NULL,
  admin              INTEGER NOT NULL DEFAULT 0 CHECK (admin IN (0, 1)),
  rating_ceiling     INTEGER, -- normalized age rank; NULL is no ceiling
  block_unrated      INTEGER NOT NULL DEFAULT 0 CHECK (block_unrated IN (0, 1)), -- hides works with no rating
  audio_languages    TEXT NOT NULL DEFAULT '[]', -- JSON array of BCP 47 tags, most preferred first
  subtitle_languages TEXT NOT NULL DEFAULT '[]', -- likewise
  subtitle_mode      TEXT NOT NULL DEFAULT 'forced' CHECK (subtitle_mode IN ('none', 'forced', 'smart', 'always')),
  remember_tracks    INTEGER NOT NULL DEFAULT 1 CHECK (remember_tracks IN (0, 1)),
  book_speed         REAL NOT NULL DEFAULT 1 CHECK (book_speed BETWEEN 0.5 AND 3),
  autoplay_next      INTEGER NOT NULL DEFAULT 1 CHECK (autoplay_next IN (0, 1))
) STRICT;

CREATE TABLE library_grant (
  user_id    BLOB NOT NULL REFERENCES user (id) ON DELETE CASCADE,
  library_id BLOB NOT NULL REFERENCES library (id) ON DELETE CASCADE,
  PRIMARY KEY (user_id, library_id)
) STRICT, WITHOUT ROWID;

CREATE TABLE user_library (
  user_id    BLOB NOT NULL REFERENCES user (id) ON DELETE CASCADE,
  library_id BLOB NOT NULL REFERENCES library (id) ON DELETE CASCADE,
  position   INTEGER NOT NULL,
  pinned     INTEGER NOT NULL CHECK (pinned IN (0, 1)),
  PRIMARY KEY (user_id, library_id)
) STRICT, WITHOUT ROWID;

CREATE TABLE credential (
  id         BLOB PRIMARY KEY,
  user_id    BLOB NOT NULL REFERENCES user (id) ON DELETE CASCADE,
  kind       TEXT NOT NULL CHECK (kind IN ('password')),
  secret     TEXT NOT NULL, -- argon2id PHC string
  created_at INTEGER NOT NULL,
  updated_at INTEGER NOT NULL
) STRICT;

CREATE TABLE session (
  id           BLOB PRIMARY KEY,
  token_hash   BLOB NOT NULL UNIQUE, -- SHA-256 of the token
  user_id      BLOB NOT NULL REFERENCES user (id) ON DELETE CASCADE,
  kind         TEXT NOT NULL CHECK (kind IN ('browser', 'app')),
  name         TEXT NOT NULL DEFAULT '', -- the client's name
  created_at   INTEGER NOT NULL,
  last_used_at INTEGER NOT NULL, -- written when used, at most a minute behind
  client_id    TEXT,
  platform     TEXT NOT NULL DEFAULT '',
  app TEXT NOT NULL DEFAULT '', app_version TEXT NOT NULL DEFAULT '', os_version TEXT NOT NULL DEFAULT '', device_model TEXT NOT NULL DEFAULT '') STRICT;

CREATE TABLE api_key (
  id           BLOB PRIMARY KEY,
  token_hash   BLOB NOT NULL UNIQUE, -- SHA-256 of the token
  name         TEXT NOT NULL,
  created_by   BLOB NOT NULL REFERENCES user (id) ON DELETE CASCADE,
  created_at   INTEGER NOT NULL,
  last_used_at INTEGER -- NULL until it's used, then at most a minute behind
) STRICT;

CREATE TABLE cast_token (
  id           BLOB PRIMARY KEY,
  token_hash   BLOB NOT NULL UNIQUE, -- SHA-256 of the token
  session_id   BLOB NOT NULL REFERENCES session (id) ON DELETE CASCADE,
  name         TEXT NOT NULL, -- the receiver's name, such as "Living Room TV"
  receiver     TEXT NOT NULL CHECK (receiver IN ('web', 'androidTv')),
  created_at   INTEGER NOT NULL,
  last_used_at INTEGER NOT NULL -- written when used, at most a minute behind
) STRICT;

CREATE TABLE invite (
  id                 BLOB PRIMARY KEY,
  token_hash         BLOB NOT NULL UNIQUE, -- SHA-256 of the token
  created_by         BLOB NOT NULL REFERENCES user (id) ON DELETE CASCADE,
  all_libraries      INTEGER NOT NULL CHECK (all_libraries IN (0, 1)),
  stream_limit       INTEGER, -- as on user
  remote_quality_cap INTEGER, -- as on user
  expires_at         INTEGER NOT NULL,
  used_at            INTEGER,
  used_by            BLOB REFERENCES user (id) ON DELETE SET NULL,
  created_at         INTEGER NOT NULL
) STRICT;

CREATE TABLE invite_library (
  invite_id  BLOB NOT NULL REFERENCES invite (id) ON DELETE CASCADE,
  library_id BLOB NOT NULL REFERENCES library (id) ON DELETE CASCADE,
  PRIMARY KEY (invite_id, library_id)
) STRICT, WITHOUT ROWID;

CREATE TABLE library (
  id                     BLOB PRIMARY KEY,
  name                   TEXT NOT NULL,
  kind                   TEXT NOT NULL CHECK (kind IN ('movies', 'shows', 'videos', 'audiobooks', 'music')),
  use_local_metadata     INTEGER NOT NULL DEFAULT 1,
  previews               TEXT NOT NULL DEFAULT 'nightly' CHECK (previews IN ('never', 'nightly', 'nightly_and_added')),
  created_at             INTEGER NOT NULL,
  deleting_at            INTEGER,
  metadata_language      TEXT, -- BCP 47; NULL is the server's
  content_rating_country TEXT, -- ISO 3166-1 alpha-2; NULL is the server's
  markers                TEXT NOT NULL DEFAULT 'nightly_and_added'
    CHECK (markers IN ('never', 'nightly', 'nightly_and_added')),
  refresh_days           INTEGER NOT NULL DEFAULT 30 CHECK (refresh_days IN (0, 30, 60, 90)),
  subtitles              TEXT NOT NULL DEFAULT 'nightly_and_added'
    CHECK (subtitles IN ('never', 'nightly', 'nightly_and_added'))
) STRICT;

CREATE TABLE library_folder (
  id           BLOB PRIMARY KEY,
  library_id   BLOB NOT NULL REFERENCES library (id),
  path         TEXT NOT NULL UNIQUE,
  reachable    INTEGER NOT NULL DEFAULT 1,
  last_scan_at INTEGER,
  removing_at  INTEGER
) STRICT;

CREATE TABLE media_file (
  id          BLOB PRIMARY KEY,
  folder_id   BLOB NOT NULL REFERENCES library_folder (id),
  rel_path    TEXT NOT NULL,
  size        INTEGER NOT NULL,
  mtime       INTEGER NOT NULL,
  edge_hash   BLOB,    -- first and last 64 KiB, for move detection
  os_hash     INTEGER, -- OpenSubtitles' file hash
  generation  INTEGER NOT NULL DEFAULT 1,
  status      TEXT NOT NULL CHECK (status IN ('present', 'gone')),
  gone_at     INTEGER,
  container   TEXT,
  duration_ms INTEGER,
  bitrate     INTEGER,
  version_id  BLOB REFERENCES media_version (id),
  part        INTEGER CHECK ((version_id IS NULL) = (part IS NULL)),
  start_ms    INTEGER NOT NULL DEFAULT 0,
  tags        TEXT,
  probed      INTEGER,
  probe_error TEXT,
  identified  INTEGER,
  UNIQUE (folder_id, rel_path)
) STRICT;

CREATE TABLE media_chapter (
  file_id  BLOB NOT NULL REFERENCES media_file (id) ON DELETE CASCADE,
  idx      INTEGER NOT NULL,
  start_ms INTEGER NOT NULL,
  end_ms   INTEGER NOT NULL,
  title    TEXT,
  PRIMARY KEY (file_id, idx)
) STRICT, WITHOUT ROWID;

CREATE TABLE media_attachment (
  file_id   BLOB NOT NULL REFERENCES media_file (id) ON DELETE CASCADE,
  idx       INTEGER NOT NULL,
  kind      TEXT NOT NULL CHECK (kind IN ('font', 'image', 'other')),
  filename  TEXT NOT NULL,
  mime_type TEXT,
  size      INTEGER NOT NULL,
  sha256    TEXT NOT NULL,
  PRIMARY KEY (file_id, idx)
) STRICT, WITHOUT ROWID;

CREATE TABLE media_version (
  id         BLOB PRIMARY KEY,
  created_at INTEGER NOT NULL,
  edition    TEXT -- the cut its files' edition tag names, such as "Final Cut"
) STRICT, WITHOUT ROWID;

CREATE TABLE media_version_work (
  version_id BLOB NOT NULL REFERENCES media_version (id) ON DELETE CASCADE,
  work_id    BLOB NOT NULL REFERENCES work (id),
  ord        INTEGER NOT NULL,
  PRIMARY KEY (version_id, work_id)
) STRICT, WITHOUT ROWID;

CREATE TABLE work (
  rid                INTEGER PRIMARY KEY, -- the search index's rowid only
  id                 BLOB NOT NULL UNIQUE,
  kind               TEXT NOT NULL CHECK (kind IN ('movie', 'series', 'season', 'episode', 'extra', 'video', 'book', 'album', 'track')),
  parent_id          BLOB REFERENCES work (id),
  root_id            BLOB NOT NULL, -- the top ancestor (itself for a movie, series, video, book or album)
  number             INTEGER,
  parent_number      INTEGER,
  title              TEXT NOT NULL,
  sort_title         TEXT NOT NULL,
  original_title     TEXT,
  alt_titles         TEXT, -- JSON array, searched
  year               INTEGER,
  release_date       TEXT,
  overview           TEXT,
  content_rating     TEXT,
  content_rating_age INTEGER,
  community_rating   REAL,
  community_votes    INTEGER,
  ordering           TEXT, -- series: aired, dvd, absolute or an episode group ID
  extra_type         TEXT, -- extra: trailer, featurette, ...
  edition            TEXT, -- movie: the label its folder's edition tag gives it
  provisional        INTEGER NOT NULL DEFAULT 0,
  locked             INTEGER NOT NULL DEFAULT 0, -- a manual match; a root work's covers the works under it
  match_rev          INTEGER NOT NULL DEFAULT 0,
  locked_fields      TEXT, -- JSON array of fields an admin edited
  added_at           INTEGER NOT NULL,
  original_language  TEXT,
  refreshed_at       INTEGER,
  refresh_error      TEXT,
  library_id         BLOB REFERENCES library (id) ON DELETE SET NULL,
  CHECK ((kind IN ('movie', 'series', 'video', 'book', 'album')) = (parent_id IS NULL)),
  CHECK (parent_number IS NULL OR kind IN ('episode', 'track')),
  CHECK (ordering IS NULL OR kind = 'series'),
  CHECK (extra_type IS NULL OR kind = 'extra'),
  CHECK (edition IS NULL OR kind = 'movie')
) STRICT;

CREATE TABLE work_external_id (
  work_id  BLOB NOT NULL REFERENCES work (id) ON DELETE CASCADE,
  provider TEXT NOT NULL,
  kind     TEXT NOT NULL,
  ext_id   TEXT NOT NULL,
  PRIMARY KEY (work_id, provider, kind, ext_id)
) STRICT, WITHOUT ROWID;

CREATE TABLE work_library (
  library_id     BLOB NOT NULL REFERENCES library (id),
  work_id        BLOB NOT NULL REFERENCES work (id) ON DELETE CASCADE,
  is_root        INTEGER NOT NULL,
  sort_title     TEXT NOT NULL,
  added_at       INTEGER NOT NULL,
  year           INTEGER NOT NULL DEFAULT 0,
  runtime_sort   INTEGER NOT NULL DEFAULT 9223372036854775807,
  resolutions    INTEGER NOT NULL DEFAULT 0,
  dynamic_ranges INTEGER NOT NULL DEFAULT 0,
  rating_sort    INTEGER NOT NULL DEFAULT -1,
  creator_sort   TEXT NOT NULL DEFAULT '',
  last_added_at  INTEGER NOT NULL DEFAULT 0, release_key TEXT NOT NULL DEFAULT '',
  PRIMARY KEY (library_id, work_id)
) STRICT, WITHOUT ROWID;

CREATE TABLE person (
  rid       INTEGER PRIMARY KEY,
  id        BLOB NOT NULL UNIQUE,
  name      TEXT NOT NULL,
  sort_name TEXT NOT NULL,
  overview  TEXT -- biography
) STRICT;

CREATE TABLE person_external_id (
  provider  TEXT NOT NULL,
  kind      TEXT NOT NULL,
  ext_id    TEXT NOT NULL,
  person_id BLOB NOT NULL REFERENCES person (id) ON DELETE CASCADE,
  PRIMARY KEY (provider, kind, ext_id)
) STRICT, WITHOUT ROWID;

CREATE TABLE credit (
  work_id   BLOB NOT NULL REFERENCES work (id) ON DELETE CASCADE,
  person_id BLOB NOT NULL REFERENCES person (id),
  role      TEXT NOT NULL, -- free text: actor, director; later album artist, author, narrator
  ord       INTEGER NOT NULL,
  character TEXT,
  PRIMARY KEY (work_id, role, ord)
) STRICT, WITHOUT ROWID;

CREATE TABLE genre (id INTEGER PRIMARY KEY, name TEXT NOT NULL UNIQUE) STRICT;

CREATE TABLE work_genre (
  work_id  BLOB NOT NULL REFERENCES work (id) ON DELETE CASCADE,
  genre_id INTEGER NOT NULL REFERENCES genre (id),
  PRIMARY KEY (work_id, genre_id)
) STRICT, WITHOUT ROWID;

CREATE TABLE tag (id INTEGER PRIMARY KEY, name TEXT NOT NULL UNIQUE) STRICT;

CREATE TABLE work_tag (
  work_id BLOB NOT NULL REFERENCES work (id) ON DELETE CASCADE,
  tag_id  INTEGER NOT NULL REFERENCES tag (id),
  PRIMARY KEY (work_id, tag_id)
) STRICT, WITHOUT ROWID;

CREATE TABLE company (id INTEGER PRIMARY KEY, name TEXT NOT NULL UNIQUE) STRICT;

CREATE TABLE work_company (
  work_id    BLOB NOT NULL REFERENCES work (id) ON DELETE CASCADE,
  company_id INTEGER NOT NULL REFERENCES company (id),
  PRIMARY KEY (work_id, company_id)
) STRICT, WITHOUT ROWID;

CREATE TABLE collection (
  rid        INTEGER PRIMARY KEY, -- the search index's rowid only
  id         BLOB NOT NULL UNIQUE,
  key        TEXT NOT NULL UNIQUE, -- tmdb:<id>, or folder:<library id>/<path>
  name       TEXT NOT NULL,
  created_at INTEGER NOT NULL,
  sort_name  TEXT NOT NULL DEFAULT ''
) STRICT;

CREATE TABLE collection_work (
  collection_id BLOB NOT NULL REFERENCES collection (id) ON DELETE CASCADE,
  work_id       BLOB NOT NULL REFERENCES work (id) ON DELETE CASCADE,
  ord           INTEGER NOT NULL,
  PRIMARY KEY (collection_id, work_id)
) STRICT, WITHOUT ROWID;

CREATE VIRTUAL TABLE work_fts USING fts5 (
  title, alt_titles, people,
  tokenize = 'unicode61 remove_diacritics 2', prefix = '1 2 3', content = '', contentless_delete = 1
);

CREATE VIRTUAL TABLE person_fts USING fts5 (
  name,
  tokenize = 'unicode61 remove_diacritics 2', prefix = '1 2 3', content = '', contentless_delete = 1
);

CREATE VIRTUAL TABLE collection_fts USING fts5 (
  name,
  tokenize = 'unicode61 remove_diacritics 2', prefix = '1 2 3', content = '', contentless_delete = 1
);

CREATE TABLE book (
  work_id  BLOB PRIMARY KEY REFERENCES work (id) ON DELETE CASCADE,
  subtitle TEXT,
  language TEXT) STRICT, WITHOUT ROWID;

CREATE TABLE book_series (
  id         BLOB PRIMARY KEY,
  key        TEXT NOT NULL UNIQUE,
  name       TEXT NOT NULL,
  sort_name  TEXT NOT NULL,
  created_at INTEGER NOT NULL
) STRICT;

CREATE TABLE book_series_book (
  series_id      BLOB NOT NULL REFERENCES book_series (id) ON DELETE CASCADE,
  work_id        BLOB NOT NULL REFERENCES work (id) ON DELETE CASCADE,
  position_label TEXT,
  position_num   REAL,
  is_primary     INTEGER NOT NULL DEFAULT 0 CHECK (is_primary IN (0, 1)),
  PRIMARY KEY (series_id, work_id)
) STRICT, WITHOUT ROWID;

CREATE TABLE scan_dir (
  folder_id           BLOB NOT NULL REFERENCES library_folder (id) ON DELETE CASCADE,
  path                TEXT NOT NULL, -- relative to the library folder; "." for the folder itself
  mtime               INTEGER NOT NULL,
  listed_at           INTEGER NOT NULL,
  local_metadata_hash TEXT NOT NULL DEFAULT '', -- names and times of hint, NFO and artwork files, to notice changes
  PRIMARY KEY (folder_id, path)
) STRICT, WITHOUT ROWID;

CREATE TABLE scan_folder (
  folder_id      BLOB PRIMARY KEY REFERENCES library_folder (id) ON DELETE CASCADE,
  full_walk_at   INTEGER,
  full_requested INTEGER NOT NULL DEFAULT 0
) STRICT, WITHOUT ROWID;

CREATE TABLE match (
  library_id BLOB NOT NULL REFERENCES library (id) ON DELETE CASCADE,
  subject    TEXT NOT NULL, -- a folder path, or folder|title key|year for a loose movie
  source     TEXT NOT NULL CHECK (source IN ('manual', 'path', 'nfo', 'search')),
  query      TEXT NOT NULL, -- the ID or title and year looked up; empty for manual
  status     TEXT NOT NULL CHECK (status IN ('matched', 'unmatched')),
  provider   TEXT,          -- the accepted candidate, when matched
  kind       TEXT,
  ext_id     TEXT,
  title      TEXT,
  year       INTEGER,
  score      INTEGER,       -- 0 to 100, for a search
  ordering   TEXT,          -- the episode ordering the folder's episodes were placed in
  updated_at INTEGER NOT NULL,
  PRIMARY KEY (library_id, subject),
  CHECK ((status = 'matched') = (ext_id IS NOT NULL))
) STRICT, WITHOUT ROWID;

CREATE TABLE work_folder (
  library_id BLOB NOT NULL REFERENCES library (id) ON DELETE CASCADE,
  subject    TEXT NOT NULL,
  work_id    BLOB NOT NULL UNIQUE REFERENCES work (id) ON DELETE CASCADE,
  PRIMARY KEY (library_id, subject)
) STRICT, WITHOUT ROWID;

CREATE TABLE provider_cache (
  provider   TEXT NOT NULL,
  key        TEXT NOT NULL,
  body       BLOB,
  fetched_at INTEGER NOT NULL,
  expires_at INTEGER NOT NULL,
  PRIMARY KEY (provider, key)
) STRICT;

CREATE TABLE artwork (
  id        BLOB PRIMARY KEY,
  work_id   BLOB REFERENCES work (id) ON DELETE CASCADE,
  person_id BLOB REFERENCES person (id) ON DELETE CASCADE,
  kind      TEXT NOT NULL CHECK (kind IN ('poster', 'backdrop', 'logo', 'still', 'photo')),
  source    TEXT NOT NULL CHECK (source IN ('provider', 'local')),
  provider  TEXT,
  origin    TEXT NOT NULL,
  folder    TEXT,
  width     INTEGER,
  height    INTEGER,
  language  TEXT, -- ISO 639-1; NULL for textless or unknown
  ord       INTEGER NOT NULL,
  listed_at INTEGER NOT NULL, preview TEXT,
  CHECK ((work_id IS NULL) <> (person_id IS NULL))
) STRICT;

CREATE TABLE user_state (
  user_id        BLOB NOT NULL REFERENCES user (id) ON DELETE CASCADE,
  work_id        BLOB NOT NULL REFERENCES work (id) ON DELETE CASCADE DEFERRABLE INITIALLY DEFERRED,
  played         INTEGER NOT NULL DEFAULT 0,
  play_count     INTEGER NOT NULL DEFAULT 0,
  position_ms    INTEGER NOT NULL DEFAULT 0,
  resumable      INTEGER NOT NULL DEFAULT 0, -- past the Continue Watching floor and not finished
  rating         INTEGER,
  last_played_at INTEGER,
  updated_at     INTEGER NOT NULL,
  version_id     BLOB, continue_removed_at INTEGER, -- the version may be gone
  PRIMARY KEY (user_id, work_id)
) STRICT, WITHOUT ROWID;

CREATE TABLE play_event (
  id          BLOB PRIMARY KEY,
  user_id     BLOB NOT NULL REFERENCES user (id) ON DELETE CASCADE,
  work_id     BLOB NOT NULL REFERENCES work (id) ON DELETE CASCADE DEFERRABLE INITIALLY DEFERRED,
  version_id  BLOB NOT NULL, -- the version may be gone; history stays
  play_id     BLOB NOT NULL, -- the play it came from
  started_at  INTEGER NOT NULL,
  ended_at    INTEGER NOT NULL,
  position_ms INTEGER NOT NULL,
  completed   INTEGER NOT NULL DEFAULT 0 -- reached the played threshold
) STRICT;

CREATE TABLE track_choice (
  user_id           BLOB NOT NULL REFERENCES user (id) ON DELETE CASCADE,
  series_id         BLOB NOT NULL REFERENCES work (id) ON DELETE CASCADE DEFERRABLE INITIALLY DEFERRED,
  audio_language    TEXT,
  subtitle_language TEXT,
  subtitle_kind     TEXT, -- off, forced, full or sdh
  updated_at        INTEGER NOT NULL,
  PRIMARY KEY (user_id, series_id)
) STRICT, WITHOUT ROWID;

CREATE TABLE media_marker (
  file_id    BLOB NOT NULL REFERENCES media_file (id) ON DELETE CASCADE,
  generation INTEGER NOT NULL,
  kind       TEXT NOT NULL CHECK (kind IN ('intro', 'recap', 'credits')),
  source     TEXT NOT NULL CHECK (source IN ('fingerprint', 'manual')),
  start_ms   INTEGER NOT NULL,
  end_ms     INTEGER,
  final      INTEGER NOT NULL DEFAULT 0 CHECK (final IN (0, 1)),
  reason     TEXT NOT NULL DEFAULT '',
  PRIMARY KEY (file_id, kind, source),
  CHECK (end_ms IS NOT NULL OR source = 'manual'),
  CHECK (final = 0 OR kind = 'credits')
) STRICT, WITHOUT ROWID;

CREATE TABLE marker_file (
  file_id    BLOB PRIMARY KEY REFERENCES media_file (id) ON DELETE CASCADE,
  generation INTEGER NOT NULL,
  rules      INTEGER NOT NULL,
  state      TEXT NOT NULL CHECK (state IN ('done', 'none', 'failed')),
  reason     TEXT CHECK ((state = 'failed') = (reason IS NOT NULL)),
  updated_at INTEGER NOT NULL
) STRICT, WITHOUT ROWID;

CREATE TABLE preview_file (
  file_id    BLOB PRIMARY KEY REFERENCES media_file (id) ON DELETE CASCADE,
  generation INTEGER NOT NULL,
  state      TEXT NOT NULL CHECK (state IN ('done', 'failed')),
  reason     TEXT CHECK ((state = 'failed') = (reason IS NOT NULL)),
  updated_at INTEGER NOT NULL
) STRICT, WITHOUT ROWID;

CREATE TABLE subtitle_file (
  file_id    BLOB PRIMARY KEY REFERENCES media_file (id) ON DELETE CASCADE,
  generation INTEGER NOT NULL,
  state      TEXT NOT NULL CHECK (state IN ('done', 'failed')),
  reason     TEXT CHECK ((state = 'failed') = (reason IS NOT NULL)),
  updated_at INTEGER NOT NULL
) STRICT, WITHOUT ROWID;

CREATE TABLE task (
  name     TEXT PRIMARY KEY,
  finished INTEGER NOT NULL, -- when the last run ended
  summary  TEXT,             -- what the last run did, or that it was stopped
  error    TEXT              -- why the last run failed
) STRICT, WITHOUT ROWID;

CREATE TABLE "media_track" (
  id               BLOB PRIMARY KEY,
  file_id          BLOB NOT NULL REFERENCES media_file (id) ON DELETE CASCADE,
  source           TEXT NOT NULL CHECK (source IN ('embedded', 'external', 'downloaded')),
  stream_index     INTEGER,
  rel_path         TEXT,
  type             TEXT NOT NULL CHECK (type IN ('video', 'audio', 'subtitle')),
  codec            TEXT NOT NULL,
  language         TEXT,
  title            TEXT,
  is_default       INTEGER NOT NULL DEFAULT 0,
  forced           INTEGER NOT NULL DEFAULT 0,
  hearing_impaired INTEGER NOT NULL DEFAULT 0,
  info             TEXT,
  UNIQUE (file_id, stream_index),
  UNIQUE (file_id, source, rel_path),
  CHECK ((source = 'embedded') = (stream_index IS NOT NULL)),
  CHECK ((source = 'embedded') = (rel_path IS NULL)),
  CHECK (source = 'embedded' OR type = 'subtitle')
) STRICT;

CREATE TABLE user_home_row (
  user_id  BLOB NOT NULL REFERENCES user (id) ON DELETE CASCADE,
  row_id   TEXT NOT NULL,
  position INTEGER,
  shown    INTEGER NOT NULL CHECK (shown IN (0, 1)),
  PRIMARY KEY (user_id, row_id)
) STRICT, WITHOUT ROWID;

CREATE TABLE list (
  id         BLOB PRIMARY KEY,
  user_id    BLOB NOT NULL REFERENCES user (id) ON DELETE CASCADE,
  name       TEXT NOT NULL COLLATE NOCASE,
  built_in   INTEGER NOT NULL DEFAULT 0 CHECK (built_in IN (0, 1)),
  created_at INTEGER NOT NULL, query TEXT, sort TEXT NOT NULL DEFAULT 'custom'
  CHECK (sort IN ('custom', 'title', 'releaseDate', 'rating', 'dateAdded')),
  UNIQUE (user_id, name)
) STRICT;

CREATE TABLE download (
  id         BLOB PRIMARY KEY,
  user_id    BLOB NOT NULL REFERENCES user (id) ON DELETE CASCADE,
  session_id BLOB NOT NULL REFERENCES session (id) ON DELETE CASCADE,
  work_id    BLOB NOT NULL,
  version_id BLOB NOT NULL,
  request    TEXT NOT NULL, -- JSON: what the device asked for; preparing it and Retry plan it again
  delivered  TEXT NOT NULL, -- JSON: the download as the device gets it: its parts and tracks, as planned, then as made
  state      TEXT NOT NULL CHECK (state IN ('queued', 'preparing', 'ready', 'failed')),
  reason     TEXT,          -- why it failed: a playback reason code
  created_at INTEGER NOT NULL,
  queued_at  INTEGER NOT NULL,
  settled_at INTEGER        -- when it became ready or failed
) STRICT;

CREATE TABLE "activity" (
  id   BLOB PRIMARY KEY,
  at   INTEGER NOT NULL,
  kind TEXT NOT NULL CHECK (kind IN ('playStarted', 'playFinished', 'added', 'signedIn', 'signInFailed',
    'userJoined', 'passwordChanged', 'taskEnded', 'problemRaised')),
  data TEXT NOT NULL
) STRICT;

CREATE TABLE "list_work" (
  list_id  BLOB NOT NULL REFERENCES list (id) ON DELETE CASCADE,
  work_id  BLOB NOT NULL REFERENCES work (id) ON DELETE CASCADE DEFERRABLE INITIALLY DEFERRED,
  added_at INTEGER NOT NULL,
  position INTEGER NOT NULL,
  PRIMARY KEY (list_id, work_id)
) STRICT, WITHOUT ROWID;

CREATE TABLE trailer (
  id           BLOB PRIMARY KEY,
  work_id      BLOB NOT NULL REFERENCES work (id) ON DELETE CASCADE,
  ord          INTEGER NOT NULL,
  key          TEXT NOT NULL,
  title        TEXT NOT NULL) STRICT;

CREATE TABLE "image" (
  id            BLOB PRIMARY KEY,
  work_id       BLOB REFERENCES work (id) ON DELETE CASCADE,
  person_id     BLOB REFERENCES person (id) ON DELETE CASCADE,
  collection_id BLOB REFERENCES collection (id) ON DELETE CASCADE,
  trailer_id    BLOB REFERENCES trailer (id) ON DELETE CASCADE,
  kind          TEXT NOT NULL CHECK (kind IN ('poster', 'backdrop', 'logo', 'banner', 'thumb', 'still', 'photo')),
  source        TEXT NOT NULL CHECK (source IN ('provider', 'local', 'upload')),
  origin        TEXT NOT NULL,
  origin_mtime  INTEGER, -- a local file's mtime, to notice it changing
  width         INTEGER NOT NULL,
  height        INTEGER NOT NULL,
  blurhash      TEXT NOT NULL,
  chosen        INTEGER NOT NULL DEFAULT 0 CHECK (chosen IN (0, 1)), -- an admin chose or uploaded it; refreshes keep it
  fetched_at    INTEGER NOT NULL,
  CHECK ((work_id IS NOT NULL) + (person_id IS NOT NULL) + (collection_id IS NOT NULL) + (trailer_id IS NOT NULL) = 1)
) STRICT;

CREATE TABLE work_recommendation (
  work_id BLOB NOT NULL REFERENCES work (id) ON DELETE CASCADE,
  ord     INTEGER NOT NULL,
  ext_id  TEXT NOT NULL,
  PRIMARY KEY (work_id, ord)
) STRICT, WITHOUT ROWID;

CREATE UNIQUE INDEX credential_user ON credential (user_id, kind);

CREATE INDEX session_user ON session (user_id);

CREATE INDEX session_browser_used ON session (last_used_at) WHERE kind = 'browser';

CREATE UNIQUE INDEX session_client ON session (user_id, client_id) WHERE client_id IS NOT NULL;

CREATE INDEX api_key_created_by ON api_key (created_by);

CREATE INDEX cast_token_session ON cast_token (session_id);

CREATE INDEX cast_token_used ON cast_token (last_used_at);

CREATE INDEX cast_token_created ON cast_token (created_at);

CREATE INDEX library_folder_library ON library_folder (library_id);

CREATE INDEX media_file_hash ON media_file (size, edge_hash) WHERE edge_hash IS NOT NULL;

CREATE UNIQUE INDEX media_file_version ON media_file (version_id, part) WHERE version_id IS NOT NULL;

CREATE INDEX media_file_gone ON media_file (gone_at, id) WHERE status = 'gone';

CREATE INDEX media_file_behind ON media_file (folder_id)
  WHERE status = 'present' AND (probed IS NOT generation OR identified IS NOT generation);

CREATE INDEX media_file_probe_failed ON media_file (mtime) WHERE probe_error IS NOT NULL;

CREATE INDEX media_attachment_sha256 ON media_attachment (sha256);

CREATE INDEX media_version_work_work ON media_version_work (work_id);

CREATE INDEX work_children ON work (parent_id, number);

CREATE INDEX work_root ON work (root_id, kind, parent_number, number);

CREATE INDEX work_refresh_failed ON work (refreshed_at) WHERE refresh_error IS NOT NULL;

CREATE INDEX work_external_id_ext ON work_external_id (provider, kind, ext_id);

CREATE INDEX work_library_recent ON work_library (library_id, added_at DESC);

CREATE UNIQUE INDEX work_library_work ON work_library (work_id);

CREATE INDEX person_name ON person (name);

CREATE INDEX person_external_id_person ON person_external_id (person_id);

CREATE INDEX credit_person ON credit (person_id);

CREATE INDEX collection_work_work ON collection_work (work_id);

CREATE INDEX book_series_name ON book_series (name);

CREATE INDEX book_series_book_work ON book_series_book (work_id);

CREATE INDEX provider_cache_expires ON provider_cache (expires_at);

CREATE UNIQUE INDEX artwork_work ON artwork (work_id, kind, origin) WHERE work_id IS NOT NULL;

CREATE UNIQUE INDEX artwork_person ON artwork (person_id, kind, origin) WHERE person_id IS NOT NULL;

CREATE INDEX user_state_resume ON user_state (user_id, last_played_at DESC) WHERE resumable;

CREATE INDEX user_state_work ON user_state (work_id);

CREATE INDEX play_event_user ON play_event (user_id, started_at DESC);

CREATE INDEX play_event_work ON play_event (work_id);

CREATE INDEX play_event_started ON play_event (started_at DESC);

CREATE UNIQUE INDEX play_event_play ON play_event (play_id, work_id);

CREATE INDEX media_track_extracted ON media_track (file_id)
WHERE type = 'subtitle' AND lower(codec) IN ('ass', 'ssa', 'hdmv_pgs_subtitle', 'pgs', 'sup');

CREATE UNIQUE INDEX list_built_in ON list (user_id) WHERE built_in;

CREATE INDEX download_user ON download (user_id);

CREATE INDEX download_session ON download (session_id, created_at);

CREATE INDEX download_queue ON download (queued_at, id) WHERE state IN ('queued', 'preparing');

CREATE INDEX download_settled ON download (settled_at) WHERE settled_at IS NOT NULL;

CREATE INDEX activity_at ON activity (at, id);

CREATE INDEX activity_kind ON activity (kind, at, id);

CREATE INDEX work_library_title ON work_library (library_id, sort_title, work_id, is_root) WHERE is_root;

CREATE INDEX work_library_release ON work_library (library_id, release_key DESC, sort_title, work_id, is_root) WHERE is_root;

CREATE INDEX work_library_runtime ON work_library (library_id, runtime_sort, sort_title, work_id, is_root) WHERE is_root;

CREATE INDEX work_library_rating ON work_library (library_id, rating_sort DESC, sort_title, work_id, is_root) WHERE is_root;

CREATE INDEX work_library_creator ON work_library (library_id, creator_sort, sort_title, work_id, is_root) WHERE is_root;

CREATE INDEX work_library_last_added ON work_library (library_id, last_added_at DESC, sort_title, work_id, is_root) WHERE is_root;

CREATE INDEX work_library_added ON work_library (library_id, added_at DESC, sort_title, work_id, is_root) WHERE is_root;

CREATE INDEX list_work_position ON list_work (list_id, position);

CREATE INDEX list_work_work ON list_work (work_id);

CREATE UNIQUE INDEX image_work ON image (work_id, kind) WHERE work_id IS NOT NULL;

CREATE UNIQUE INDEX image_person ON image (person_id, kind) WHERE person_id IS NOT NULL;

CREATE UNIQUE INDEX image_collection ON image (collection_id, kind) WHERE collection_id IS NOT NULL;

CREATE UNIQUE INDEX image_trailer ON image (trailer_id, kind) WHERE trailer_id IS NOT NULL;

CREATE UNIQUE INDEX trailer_work ON trailer (work_id, key);

CREATE INDEX work_genre_genre ON work_genre (genre_id, work_id);

CREATE INDEX work_tag_tag ON work_tag (tag_id, work_id);

CREATE INDEX work_company_company ON work_company (company_id, work_id);

CREATE VIEW work_browse_keys AS
SELECT w.id AS work_id,
  coalesce(w.year, 0) AS year,
  CAST(coalesce((SELECT nullif(sum(f.duration_ms), 0) FROM media_file f
    WHERE f.version_id = (SELECT min(vw.version_id) FROM media_version_work vw WHERE vw.work_id = w.id
      AND NOT EXISTS (SELECT 1 FROM media_file g WHERE g.version_id = vw.version_id AND g.status = 'gone'))),
    9223372036854775807) AS INTEGER) AS runtime_sort,
  CAST(coalesce((SELECT
      max(v.width >= 3200) * 8 + max(v.width >= 1700 AND v.width < 3200) * 4
      + max(v.width >= 1200 AND v.width < 1700) * 2 + max(v.width < 1200)
    FROM (SELECT coalesce(json_extract(t.info, '$.width'), 0) AS width
      FROM media_version_work vw
      JOIN media_file p ON p.version_id = vw.version_id AND p.part = 1
      JOIN media_track t ON t.file_id = p.id AND t.type = 'video'
      WHERE vw.work_id = w.id AND NOT coalesce(json_extract(t.info, '$.attached_picture'), 0)
        AND NOT EXISTS (SELECT 1 FROM media_file g WHERE g.version_id = vw.version_id AND g.status = 'gone')) v), 0) AS INTEGER) AS resolutions,
  CAST(coalesce((SELECT
      max(json_extract(t.info, '$.range') IN ('hdr10', 'hlg'))
      + max(coalesce(json_extract(t.info, '$.dolby_vision_profile'), 0) > 0) * 2
    FROM media_version_work vw
    JOIN media_file p ON p.version_id = vw.version_id AND p.part = 1
    JOIN media_track t ON t.file_id = p.id AND t.type = 'video'
    WHERE vw.work_id = w.id AND NOT coalesce(json_extract(t.info, '$.attached_picture'), 0)
      AND NOT EXISTS (SELECT 1 FROM media_file g WHERE g.version_id = vw.version_id AND g.status = 'gone')), 0) AS INTEGER) AS dynamic_ranges,
  CAST(CASE WHEN w.release_date IS NOT NULL THEN substr(w.release_date || '-01-01', 1, 10)
    WHEN w.year > 0 THEN printf('%04d-01-01', w.year) ELSE '' END AS TEXT) AS release_key,
  CAST(coalesce((w.community_votes * w.community_rating + 325.0) / (w.community_votes + 50) * 1000, -1) AS INTEGER) AS rating_sort,
  CAST(coalesce((SELECT p.sort_name FROM credit c JOIN person p ON p.id = c.person_id
    WHERE c.work_id = w.id AND c.role = 'author' ORDER BY c.ord LIMIT 1), '') AS TEXT) AS creator_sort
FROM work w;
