package subtitles

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"golang.org/x/text/language"

	"github.com/mmcdole/kivo/internal/atomicfile"
	"github.com/mmcdole/kivo/internal/catalog"
	"github.com/mmcdole/kivo/internal/id"
	"github.com/mmcdole/kivo/internal/media"
	"github.com/mmcdole/kivo/internal/store"
	"github.com/mmcdole/kivo/internal/users"
)

// SubtitleSearch is what a subtitle search asks for.
type SubtitleSearch struct {
	// Languages are BCP 47 tags. Empty means the user's subtitle language,
	// or else the file's metadata language.
	Languages []string
}

// SubtitleResult is a subtitle OpenSubtitles offers for a file.
type SubtitleResult struct {
	ID              string // opaque; pass it to DownloadSubtitle
	Language        string // a BCP 47 tag
	Release         string // the release the subtitle was made for
	HearingImpaired bool
	Forced          bool // covers only the foreign-language parts
	Downloads       int
	HashMatch       bool // made for this exact file
}

// downloadFormats are the subtitle file formats kept as downloaded tracks.
var downloadFormats = []string{"srt", "ass", "ssa", "vtt"}

// Refused says what OpenSubtitles refuses of the saved credentials: "key",
// "account", or "" while it refuses neither.
func (s *Service) Refused() string {
	return s.openSubtitles.refused(s.deps.Settings.Get())
}

// CheckCredentials asks OpenSubtitles whether it accepts credentials that
// differ from the saved ones, before they're saved. It asks nothing when
// they're as saved, or when there's no key. It returns ErrKeyRejected or
// ErrAccountRejected, each about its settings field, when OpenSubtitles
// refuses them, and ErrUnavailable when it can't say.
func (s *Service) CheckCredentials(ctx context.Context, key, user, password string) error {
	st := s.deps.Settings.Get()
	if key == "" || (key == st.OpenSubtitlesKey && user == st.OpenSubtitlesUsername && password == st.OpenSubtitlesPassword) {
		return nil
	}
	return s.openSubtitles.check(ctx, key, user, password)
}

// SearchSubtitles searches OpenSubtitles for subtitles for a file the
// viewer can see. Results are ordered best first, as rank orders them,
// with SDH first when the viewer's last subtitles for the file's series
// were SDH.
func (s *Service) SearchSubtitles(ctx context.Context, v users.Viewer, file id.ID, q SubtitleSearch) ([]SubtitleResult, error) {
	u, err := s.deps.Users.User(ctx, v.User())
	if err != nil {
		return nil, err
	}
	f, err := s.visibleFile(ctx, v, file)
	if err != nil {
		return nil, err
	}
	langs := q.Languages
	if len(langs) == 0 && u.Playback.SubtitleLanguage != "" {
		langs = []string{u.Playback.SubtitleLanguage}
	}
	results, err := s.search(ctx, f, langs)
	if err != nil {
		return nil, err
	}
	rank(results, s.prefersSDH(ctx, u, file))
	return results, nil
}

// prefersSDH reports whether the user's last subtitle choice for the series
// a file is an episode of was one for the deaf and hard of hearing. Only a
// user who remembers track choices has one. Anything it can't read is no.
func (s *Service) prefersSDH(ctx context.Context, u users.User, file id.ID) bool {
	ver, err := s.deps.Catalog.VersionOfFile(ctx, file)
	if err != nil || len(ver.Works) == 0 {
		return false
	}
	_, c, ok, err := s.deps.Userstate.SeriesChoice(ctx, u, ver.Works[0])
	return err == nil && ok && c.SubtitleKind == "sdh"
}

// visibleFile returns a file the viewer may see, which is a part of a
// version of a work the viewer sees. Any other file returns
// catalog.ErrNotFound.
func (s *Service) visibleFile(ctx context.Context, v users.Viewer, file id.ID) (catalog.File, error) {
	f, err := s.deps.Catalog.File(ctx, file)
	if err != nil {
		return catalog.File{}, err
	}
	ver, err := s.deps.Catalog.VersionOfFile(ctx, file)
	if err != nil {
		return catalog.File{}, err
	}
	for _, w := range ver.Works {
		if s.deps.Catalog.Visible(ctx, v, w) == nil {
			return f, nil
		}
	}
	return catalog.File{}, fmt.Errorf("%w: file %s", catalog.ErrNotFound, file)
}

// rank orders results best first. Results made for this file come first.
// Then full subtitles come before forced ones. Then subtitles that aren't
// for the deaf and hard of hearing come before SDH ones, or the other way
// round with preferSDH. Last, the most downloaded come first.
func rank(results []SubtitleResult, preferSDH bool) {
	sdh := func(r SubtitleResult) int {
		if r.HearingImpaired == preferSDH {
			return 0
		}
		return 1
	}
	slices.SortStableFunc(results, func(a, b SubtitleResult) int {
		return cmp.Or(-cmp.Compare(boolRank(a.HashMatch), boolRank(b.HashMatch)),
			cmp.Compare(boolRank(a.Forced), boolRank(b.Forced)), cmp.Compare(sdh(a), sdh(b)),
			-cmp.Compare(a.Downloads, b.Downloads))
	})
}

func boolRank(b bool) int {
	if b {
		return 1
	}
	return 0
}

// DownloadedSubtitle is a subtitle downloaded for a file, and the
// downloaded subtitles it replaced.
type DownloadedSubtitle struct {
	Track    catalog.SubtitleFile
	Replaced []id.ID
}

// DownloadSubtitle downloads a subtitle result from SearchSubtitles into
// data/subtitles/. It attaches the subtitle to a file the viewer sees, as a
// downloaded subtitle titled with the result's release. From then on,
// every user who sees the file has it. It replaces the file's existing
// downloaded subtitle with the same language and forced flag, if there is
// one.
func (s *Service) DownloadSubtitle(ctx context.Context, v users.Viewer, file id.ID, result string) (DownloadedSubtitle, error) {
	if _, err := s.visibleFile(ctx, v, file); err != nil {
		return DownloadedSubtitle{}, err
	}
	got, err := s.fetch(ctx, result)
	if err != nil {
		return DownloadedSubtitle{}, err
	}
	r := got.result
	t := catalog.SubtitleFile{
		RelPath: path.Join(file.String(), got.name), Format: strings.TrimPrefix(path.Ext(got.name), "."),
		Language: r.Language, Title: r.Release, Forced: r.Forced, HearingImpaired: r.HearingImpaired,
	}
	d, err := s.storeSubtitle(ctx, file, t, got.data)
	if err != nil {
		return DownloadedSubtitle{}, err
	}
	slog.InfoContext(ctx, "subtitles: subtitle downloaded", "file", file, "language", r.Language, "release", r.Release, "replaced", len(d.Replaced))
	return d, nil
}

// storeSubtitle writes a subtitle's data at t.RelPath under
// data/subtitles/. It attaches the subtitle to the file as a downloaded
// subtitle, or updates the one already at that path. It removes the
// downloaded subtitles it replaces, along with their files.
func (s *Service) storeSubtitle(ctx context.Context, file id.ID, t catalog.SubtitleFile, data []byte) (DownloadedSubtitle, error) {
	// Keep an older download's cleanup from deleting a newer replacement.
	unlock, err := s.downloads.Lock(ctx, file)
	if err != nil {
		return DownloadedSubtitle{}, err
	}
	defer unlock()
	if err := atomicfile.Write(s.DownloadedPath(t), data); err != nil {
		return DownloadedSubtitle{}, err
	}
	var replaced []catalog.SubtitleFile
	err = s.db.Write(ctx, func(ctx context.Context, tx *store.Tx) error {
		var err error
		if t.ID, err = s.deps.Catalog.AddDownloadedSubtitle(ctx, tx, file, t); err != nil {
			return err
		}
		replaced, err = s.deps.Catalog.DropReplacedSubtitles(ctx, tx, file, t.ID)
		return err
	})
	if err != nil {
		return DownloadedSubtitle{}, err
	}
	t.Downloaded = true
	d := DownloadedSubtitle{Track: t}
	for _, x := range replaced {
		d.Replaced = append(d.Replaced, x.ID)
		if err := os.Remove(s.DownloadedPath(x)); err != nil && !errors.Is(err, fs.ErrNotExist) {
			slog.WarnContext(ctx, "subtitles: replaced subtitle's file", "file", file, "path", x.RelPath, "err", err)
		}
	}
	return d, nil
}

// DownloadedPath returns where a downloaded subtitle's file is kept, under
// data/subtitles/.
func (s *Service) DownloadedPath(t catalog.SubtitleFile) string {
	return filepath.Join(s.deps.SubtitleDir, filepath.FromSlash(t.RelPath))
}

// search searches OpenSubtitles for subtitles for a file, by its hash and
// its work's IDs. It searches in languages (BCP 47 tags), or in the
// library's metadata language when languages is empty. Without an
// OpenSubtitles key it returns ErrNotConfigured. An invalid language
// returns ErrNotFound.
func (s *Service) search(ctx context.Context, f catalog.File, languages []string) ([]SubtitleResult, error) {
	st := s.deps.Settings.Get()
	a := s.openSubtitles.account(st)
	if a == nil {
		return nil, fmt.Errorf("%w: OpenSubtitles", ErrNotConfigured)
	}
	params, err := s.subtitleQuery(ctx, f)
	if err != nil {
		return nil, err
	}
	var langs []string
	for _, l := range languages {
		tag, err := language.Parse(l)
		if err != nil {
			return nil, fmt.Errorf("%w: subtitle language %q", ErrNotFound, l)
		}
		if l := openSubtitlesLanguage(tag); l != "" {
			langs = append(langs, l)
		}
	}
	if len(langs) == 0 {
		lib, err := s.deps.Catalog.Library(ctx, f.Library)
		if err != nil {
			return nil, err
		}
		langs = []string{media.BaseLanguage(cmp.Or(lib.MetadataLanguage, st.MetadataLanguage))}
	}
	slices.Sort(langs)
	params.Set("languages", strings.Join(slices.Compact(langs), ","))
	return s.openSubtitles.search(ctx, a, params)
}

// subtitleQuery describes a file to OpenSubtitles. It sends the file's
// hash, plus one of these: the movie's TMDb or IMDb ID, the series' TMDb
// ID with season and episode, or, failing those, the title.
func (s *Service) subtitleQuery(ctx context.Context, f catalog.File) (url.Values, error) {
	v, err := s.deps.Catalog.VersionOfFile(ctx, f.ID)
	if err != nil {
		return nil, err
	}
	w, err := s.deps.Catalog.Work(ctx, v.Works[0])
	if err != nil {
		return nil, err
	}
	p := url.Values{}
	if f.Probe.OSHash != 0 {
		p.Set("moviehash", fmt.Sprintf("%016x", f.Probe.OSHash))
	}
	ext := func(w catalog.Work, provider string) string {
		for _, x := range w.ExternalIDs {
			if x.Provider == provider {
				return x.ID
			}
		}
		return ""
	}
	switch {
	case w.Kind == catalog.KindEpisode && !w.Root.IsZero():
		series, err := s.deps.Catalog.Work(ctx, w.Root)
		if err != nil {
			return nil, err
		}
		if id := ext(series, "tmdb"); id != "" {
			p.Set("parent_tmdb_id", id)
			p.Set("season_number", strconv.Itoa(w.ParentNumber))
			p.Set("episode_number", strconv.Itoa(w.Number))
			return p, nil
		}
	case ext(w, "tmdb") != "":
		p.Set("tmdb_id", ext(w, "tmdb"))
		return p, nil
	case ext(w, "imdb") != "":
		p.Set("imdb_id", strings.TrimPrefix(ext(w, "imdb"), "tt"))
		return p, nil
	}
	p.Set("query", strings.ToLower(w.Title))
	return p, nil
}

// download is a subtitle file downloaded from OpenSubtitles.
type download struct {
	result SubtitleResult // decoded from the result ID: the language, release and flags
	// name is the file's name among a file's downloaded subtitles. It's
	// built from the language and OpenSubtitles' file ID, with the
	// format's extension.
	name string
	data []byte
}

// fetch downloads a result that search returned, by its ID. ErrQuota means
// the day's downloads are used up. An ID that search didn't give returns
// ErrNotFound.
func (s *Service) fetch(ctx context.Context, result string) (download, error) {
	a := s.openSubtitles.account(s.deps.Settings.Get())
	if a == nil {
		return download{}, fmt.Errorf("%w: OpenSubtitles", ErrNotConfigured)
	}
	fileID, r, ok := parseSubtitleResult(result)
	if !ok {
		return download{}, fmt.Errorf("%w: subtitle result %q", ErrNotFound, result)
	}
	name, data, err := s.openSubtitles.download(ctx, a, fileID)
	if err != nil {
		return download{}, err
	}
	format := strings.TrimPrefix(strings.ToLower(path.Ext(name)), ".")
	if !slices.Contains(downloadFormats, format) {
		format = "srt" // OpenSubtitles serves SubRip unless asked otherwise
	}
	return download{result: r, name: fmt.Sprintf("%s.%d.%s", r.Language, fileID, format), data: data}, nil
}
