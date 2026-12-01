package subtitles

import (
	"cmp"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"path"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"golang.org/x/text/language"

	"github.com/mmcdole/kivo/internal/catalog"
	"github.com/mmcdole/kivo/internal/egress"
	"github.com/mmcdole/kivo/internal/media"
)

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

// openSubtitlesRegions are the regional languages OpenSubtitles
// distinguishes. Any other region searches its base language.
var openSubtitlesRegions = []string{"pt-br", "pt-pt", "zh-cn", "zh-tw"}

// openSubtitlesLanguage returns the language code OpenSubtitles uses for a
// tag.
func openSubtitlesLanguage(tag language.Tag) string {
	if t := strings.ToLower(tag.String()); slices.Contains(openSubtitlesRegions, t) {
		return t
	}
	return media.BaseLanguage(tag.String())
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

type osSearch struct {
	Data []struct {
		Attributes struct {
			Language         string `json:"language"`
			DownloadCount    int    `json:"download_count"`
			HearingImpaired  bool   `json:"hearing_impaired"`
			ForeignPartsOnly bool   `json:"foreign_parts_only"`
			Release          string `json:"release"`
			MoviehashMatch   bool   `json:"moviehash_match"`
			Files            []struct {
				FileID int `json:"file_id"`
			} `json:"files"`
		} `json:"attributes"`
	} `json:"data"`
}

// search runs one search and caches it, for a week when it found nothing
// and for a day otherwise. Parameters go in alphabetical order, as
// OpenSubtitles asks, so equal searches share a cache entry. An expired
// search is still served while OpenSubtitles is down.
func (o *openSubtitles) search(ctx context.Context, a *account, params url.Values) ([]SubtitleResult, error) {
	q := params.Encode()
	o.mu.Lock()
	c, cached := o.searches[q]
	o.mu.Unlock()
	if cached && time.Now().Before(c.expires) {
		return slices.Clone(c.results), nil
	}
	results, ttl, err := o.searchRemote(ctx, a, q)
	if errors.Is(err, ErrUnavailable) && cached {
		return slices.Clone(c.results), nil // while OpenSubtitles is down, an expired answer is better than none
	}
	if err != nil {
		return nil, err
	}
	now := time.Now()
	o.mu.Lock()
	for k, c := range o.searches {
		if now.Sub(c.expires) > keepStale {
			delete(o.searches, k)
		}
	}
	o.searches[q] = cachedSearch{results: results, expires: now.Add(ttl)}
	o.mu.Unlock()
	return slices.Clone(results), nil
}

// searchRemote asks OpenSubtitles for a search, and returns its results
// and how long to cache them.
func (o *openSubtitles) searchRemote(ctx context.Context, a *account, q string) ([]SubtitleResult, time.Duration, error) {
	if err := o.limit.Down(time.Now(), ErrUnavailable, "OpenSubtitles"); err != nil {
		return nil, 0, err
	}
	if err := o.limit.Wait(ctx); err != nil {
		return nil, 0, err
	}
	resp, err := o.get.Get(ctx, openSubtitlesAPI+"/subtitles?"+q, a.header())
	switch {
	case ctx.Err() != nil:
		return nil, 0, ctx.Err()
	case errors.Is(err, egress.ErrRefused) || errors.Is(err, egress.ErrTooLarge):
		return nil, 0, err // the problem is this response, not OpenSubtitles as a whole
	case err != nil:
		return nil, 0, o.limit.Fail(time.Now(), 0, ErrUnavailable, "subtitles", "OpenSubtitles", err)
	}
	switch {
	case resp.Status == http.StatusOK:
		o.limit.Recovered()
		return searchResults(resp.Body)
	case resp.Status == http.StatusNotFound:
		o.limit.Recovered()
		return nil, ttlNotFound, nil
	case resp.Status == http.StatusForbidden:
		return nil, 0, o.limit.Reject(time.Now(), ErrUnavailable, "subtitles", "OpenSubtitles")
	case resp.Status == http.StatusTooManyRequests || resp.Status >= 500:
		return nil, 0, o.limit.Fail(time.Now(), resp.RetryAfter(), ErrUnavailable, "subtitles", "OpenSubtitles", fmt.Errorf("status %d", resp.Status))
	}
	return nil, 0, fmt.Errorf("the OpenSubtitles search answered %d", resp.Status)
}

// searchResults reads a search's answer, and returns its results and how
// long to cache them.
func searchResults(body []byte) ([]SubtitleResult, time.Duration, error) {
	var r osSearch
	if err := json.Unmarshal(body, &r); err != nil {
		return nil, 0, err
	}
	var out []SubtitleResult
	for _, d := range r.Data {
		a := d.Attributes
		if len(a.Files) == 0 {
			continue
		}
		tag, err := language.Parse(a.Language)
		if err != nil {
			continue
		}
		r := SubtitleResult{
			Language: tag.String(), Release: a.Release, HearingImpaired: a.HearingImpaired, Forced: a.ForeignPartsOnly,
			Downloads: a.DownloadCount, HashMatch: a.MoviehashMatch,
		}
		r.ID = subtitleResultID(a.Files[0].FileID, r)
		out = append(out, r)
	}
	if len(r.Data) == 0 {
		return out, ttlNoSubtitles, nil
	}
	return out, ttlSearch, nil
}

// subtitleResultID encodes what a later download needs into the result ID
// the client sends back. It holds the provider's file ID, the language,
// the flags and the release, in the form "123.en.hi.forced~" followed by
// the release in unpadded URL-safe base64.
func subtitleResultID(file int, r SubtitleResult) string {
	s := strconv.Itoa(file) + "." + r.Language
	if r.HearingImpaired {
		s += ".hi"
	}
	if r.Forced {
		s += ".forced"
	}
	if r.Release != "" {
		s += "~" + base64.RawURLEncoding.EncodeToString([]byte(r.Release))
	}
	return s
}

// maxRelease bounds the release a result ID carries back, in bytes.
const maxRelease = 255

// parseSubtitleResult reads a subtitleResultID back.
func parseSubtitleResult(s string) (int, SubtitleResult, bool) {
	head, release, _ := strings.Cut(s, "~")
	b, err := base64.RawURLEncoding.DecodeString(release)
	if err != nil || len(b) > maxRelease || !utf8.Valid(b) {
		return 0, SubtitleResult{}, false
	}
	parts := strings.Split(head, ".")
	file, err := strconv.Atoi(parts[0])
	if err != nil || file <= 0 || len(parts) < 2 {
		return 0, SubtitleResult{}, false
	}
	tag, err := language.Parse(parts[1])
	if err != nil {
		return 0, SubtitleResult{}, false
	}
	r := SubtitleResult{ID: s, Language: tag.String(), Release: strings.TrimSpace(string(b))}
	for _, flag := range parts[2:] {
		switch flag {
		case "hi":
			r.HearingImpaired = true
		case "forced":
			r.Forced = true
		default:
			return 0, SubtitleResult{}, false
		}
	}
	return file, r, true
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
