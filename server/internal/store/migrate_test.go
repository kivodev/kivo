package store

import (
	"context"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
)

// through returns the embedded migrations up to and including the one
// whose name ends with suffix.
func through(t *testing.T, suffix string) fstest.MapFS {
	t.Helper()
	all, err := loadMigrations(embeddedMigrations(t))
	if err != nil {
		t.Fatal(err)
	}
	n := slices.IndexFunc(all, func(m migration) bool { return strings.HasSuffix(m.name, suffix) })
	if n < 0 {
		t.Fatalf("no migration %s", suffix)
	}
	out := fstest.MapFS{}
	for _, m := range all[:n+1] {
		out[m.name] = &fstest.MapFile{Data: []byte(m.sql)}
	}
	return out
}

// 0079 makes each probed file with an embedded E-AC-3 audio track due a
// probe. Files without one, unprobed files and failed probes are left as
// they are, and every track keeps its ID.
func TestMigrationEAC3FrameSamples(t *testing.T) {
	ctx := context.Background()
	db, path := testDB(t, through(t, "_baseline.sql"))
	err := db.Write(ctx, func(ctx context.Context, tx *Tx) error {
		_, err := tx.ExecContext(ctx, `
			INSERT INTO library (id, name, kind, created_at) VALUES (x'01', 'Movies', 'movies', 0);
			INSERT INTO library_folder (id, library_id, path) VALUES (x'02', x'01', '/movies');
			INSERT INTO media_file (id, folder_id, rel_path, size, mtime, status, generation, probed, probe_error, identified) VALUES
				(x'11', x'02', 'a.mp4', 1, 0, 'present', 3, 3, NULL, 3),
				(x'12', x'02', 'b.mkv', 1, 0, 'present', 2, 2, NULL, 2),
				(x'13', x'02', 'c.mkv', 1, 0, 'present', 2, NULL, NULL, NULL),
				(x'14', x'02', 'd.mkv', 1, 0, 'present', 2, 2, 'corrupt', 2);
			INSERT INTO media_track (id, file_id, source, stream_index, type, codec, info) VALUES
				(x'a1', x'11', 'embedded', 0, 'video', 'h264', '{"width":1920}'),
				(x'a2', x'11', 'embedded', 1, 'audio', 'eac3', '{"channels":6}'),
				(x'a3', x'12', 'embedded', 0, 'video', 'h264', NULL),
				(x'a4', x'12', 'embedded', 1, 'audio', 'ac3', NULL),
				(x'a5', x'13', 'embedded', 1, 'audio', 'eac3', NULL);`)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	db.Close()
	up, err := open(ctx, path, through(t, "_eac3_frame_samples.sql"))
	if err != nil {
		t.Fatal(err)
	}
	defer up.Close()
	read := func(query string) (out string) {
		t.Helper()
		if err := up.Reader().QueryRowContext(ctx, query).Scan(&out); err != nil {
			t.Fatal(err)
		}
		return out
	}
	if got, want := read(`SELECT group_concat(hex(id) || ' ' || coalesce(probed, '-') || ' ' || coalesce(identified, '-'), ', ')
		FROM (SELECT * FROM media_file ORDER BY id)`), "11 - 3, 12 2 2, 13 - -, 14 2 2"; got != want {
		t.Errorf("files: %s, want %s", got, want)
	}
	if got := read(`SELECT group_concat(hex(id), ',') FROM (SELECT id FROM media_track ORDER BY id)`); got != "A1,A2,A3,A4,A5" {
		t.Errorf("tracks: %s", got)
	}
}

// 0081 sends back to be identified the present files in no version and the
// present parts of a version with a gone part. Settled files and gone ones
// are left as they are.
func TestMigrationRegroupMissingParts(t *testing.T) {
	ctx := context.Background()
	db, path := testDB(t, through(t, "_drop_artwork.sql"))
	err := db.Write(ctx, func(ctx context.Context, tx *Tx) error {
		_, err := tx.ExecContext(ctx, `
			INSERT INTO library (id, name, kind, created_at) VALUES (x'01', 'Books', 'audiobooks', 0);
			INSERT INTO library_folder (id, library_id, path) VALUES (x'02', x'01', '/books');
			INSERT INTO media_version (id, created_at) VALUES (x'31', 0), (x'32', 0);
			INSERT INTO media_file (id, folder_id, rel_path, size, mtime, status, generation, probed, identified, version_id, part) VALUES
				(x'11', x'02', 'A/1.mp3', 1, 0, 'present', 1, 1, 1, x'31', 1),
				(x'12', x'02', 'A/2.mp3', 1, 0, 'gone', 1, 1, 1, x'31', 2),
				(x'13', x'02', 'B/1.mp3', 1, 0, 'present', 1, 1, 1, x'32', 1),
				(x'14', x'02', 'C/1.mp3', 1, 0, 'present', 1, 1, 1, NULL, NULL),
				(x'15', x'02', 'D/1.mp3', 1, 0, 'gone', 1, 1, 1, NULL, NULL);`)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	db.Close()
	up, err := open(ctx, path, embeddedMigrations(t))
	if err != nil {
		t.Fatal(err)
	}
	defer up.Close()
	var got string
	err = up.Reader().QueryRowContext(ctx, `SELECT group_concat(hex(id) || ' ' || coalesce(identified, '-'), ', ')
		FROM (SELECT * FROM media_file ORDER BY id)`).Scan(&got)
	if err != nil {
		t.Fatal(err)
	}
	if want := "11 -, 12 1, 13 1, 14 -, 15 1"; got != want {
		t.Errorf("files: %s, want %s", got, want)
	}
}

// 0082 restores short listens without touching finished books or videos.
func TestMigrationResumeShortBookProgress(t *testing.T) {
	ctx := context.Background()
	db, path := testDB(t, through(t, "_regroup_missing_parts.sql"))
	err := db.Write(ctx, func(ctx context.Context, tx *Tx) error {
		_, err := tx.ExecContext(ctx, `
            INSERT INTO user (id, username, created_at) VALUES (x'01', 'reader', 0);
            INSERT INTO work (id, root_id, kind, title, sort_title, added_at) VALUES
                (x'11', x'11', 'book', 'Replay', 'replay', 0),
                (x'12', x'12', 'book', 'Finished', 'finished', 0),
                (x'13', x'13', 'movie', 'Movie', 'movie', 0);
            INSERT INTO user_state (user_id, work_id, played, position_ms, updated_at) VALUES
                (x'01', x'11', 1, 90000, 1),
                (x'01', x'12', 1, 0, 2),
                (x'01', x'13', 0, 90000, 3);`)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	db.Close()
	up, err := open(ctx, path, through(t, "_resume_short_book_progress.sql"))
	if err != nil {
		t.Fatal(err)
	}
	defer up.Close()
	var got string
	if err := up.Reader().QueryRowContext(ctx, `SELECT group_concat(hex(work_id)) FROM user_state WHERE resumable`).Scan(&got); err != nil {
		t.Fatal(err)
	}
	if got != "11" {
		t.Fatalf("resumable works = %s, want 11", got)
	}
}
