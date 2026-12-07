// A TMDb series' episodes, in aired order or one of its episode groups.

package metadata

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"slices"
	"strconv"

	"github.com/mmcdole/kivo/internal/catalog"
)

// TMDb's episode group types that name an ordering.
const (
	groupAbsolute = 2
	groupDVD      = 3
)

// episodeOf finds an episode in its series' aired seasons. It matches by the
// TMDb episode ID, which is the same in every ordering, and falls back to
// the episode number only when there is no ID.
//
// It looks first in the season the episode is numbered in, which is where
// the episode is in aired order. Only when the episode isn't there, because
// it is numbered in another ordering, does it read every season.
func (t *tmdb) episodeOf(ctx context.Context, sr *tmdbSeries, r workRef, lang string) (*tmdbSeason, *tmdbEpisode, error) {
	var epID int
	for _, x := range r.EpisodeIDs {
		if x.Provider == provTMDb && x.Kind == string(catalog.KindEpisode) {
			epID, _ = strconv.Atoi(x.ID)
		}
	}
	find := func(sn *tmdbSeason) *tmdbEpisode {
		for i, e := range sn.Episodes {
			byID := epID != 0 && e.ID == epID
			byNumber := epID == 0 && sn.SeasonNumber == r.Season && e.EpisodeNumber == r.Episode
			if byID || byNumber {
				return &sn.Episodes[i]
			}
		}
		return nil
	}
	for _, ref := range sr.Seasons {
		if ref.SeasonNumber != r.Season {
			continue
		}
		sn, err := t.season(ctx, sr, r.Season, lang)
		if err != nil {
			return nil, nil, err
		}
		if e := find(sn); e != nil {
			return sn, e, nil
		}
		break
	}
	if epID == 0 {
		return nil, nil, ErrNotFound // matching by number, only its own season can have it
	}
	seasons, err := t.aired(ctx, sr, lang)
	if err != nil {
		return nil, nil, err
	}
	for _, sn := range seasons {
		if e := find(sn); e != nil {
			return sn, e, nil
		}
	}
	return nil, nil, ErrNotFound
}

// aired returns every season of a series, specials included, in order.
func (t *tmdb) aired(ctx context.Context, s *tmdbSeries, lang string) ([]*tmdbSeason, error) {
	var out []*tmdbSeason
	for _, sn := range s.Seasons {
		season, err := t.season(ctx, s, sn.SeasonNumber, lang)
		if err != nil {
			return nil, err
		}
		out = append(out, season)
	}
	slices.SortFunc(out, func(a, b *tmdbSeason) int { return a.SeasonNumber - b.SeasonNumber })
	return out, nil
}

// Episodes lists a TMDb series' episodes in an ordering.
//
// An ordering that can't be resolved falls back to aired order, so one bad
// setting doesn't stop the series' new episodes from being placed. Examples
// are a DVD order when the series has none or several, or an episode group
// TMDb no longer lists. Absolute order without an absolute group numbers the
// aired episodes instead.
func (t *tmdb) episodes(ctx context.Context, series catalog.ExternalID, o Ordering, lang string, fr freshness) ([]Episode, error) {
	if !tmdbSeriesID(series) {
		return nil, fmt.Errorf("%w: %s %s", ErrNotFound, series.Provider, series.Kind)
	}
	t = t.with(fr)
	s, err := t.series(ctx, series.ID, lang)
	if err != nil {
		return nil, err
	}
	var eps []Episode
	switch o {
	case Aired, "":
		return t.airedEpisodes(ctx, s, lang)
	case Absolute, DVD:
		want := map[Ordering]int{Absolute: groupAbsolute, DVD: groupDVD}[o]
		var gid string
		if gid, err = t.groupOfType(ctx, s, want); err == nil {
			eps, err = t.group(ctx, s, gid, o, lang)
		}
		// An empty group, such as Evangelion's absolute "Specials", is not
		// an ordering.
		if err == nil && len(eps) == 0 && o == Absolute {
			err = ErrNotFound
		}
	default:
		eps, err = t.group(ctx, s, string(o), o, lang)
	}
	switch {
	case !errors.Is(err, ErrNotFound):
		return eps, err
	case o == Absolute:
		return t.absoluteFromAired(ctx, s, lang)
	}
	slog.InfoContext(ctx, "metadata: episode ordering not found; using aired order", "series", s.ID, "ordering", o)
	return t.airedEpisodes(ctx, s, lang)
}

// airedEpisodes lists a series' episodes in aired order.
func (t *tmdb) airedEpisodes(ctx context.Context, s *tmdbSeries, lang string) ([]Episode, error) {
	seasons, err := t.aired(ctx, s, lang)
	if err != nil {
		return nil, err
	}
	var out []Episode
	for _, sn := range seasons {
		for _, e := range sn.Episodes {
			out = append(out, episode(e.ID, sn.SeasonNumber, e.EpisodeNumber, e.Name, e.AirDate))
		}
	}
	return out, nil
}

// episodeGroups returns the IDs of a TMDb series' episode groups.
func (t *tmdb) episodeGroups(ctx context.Context, series catalog.ExternalID, lang string) ([]string, error) {
	if !tmdbSeriesID(series) {
		return nil, fmt.Errorf("%w: %s %s", ErrNotFound, series.Provider, series.Kind)
	}
	s, err := t.series(ctx, series.ID, lang)
	if err != nil {
		return nil, err
	}
	groups, err := t.groups(ctx, s)
	if err != nil {
		return nil, err
	}
	out := make([]string, len(groups))
	for i, g := range groups {
		out[i] = g.ID
	}
	return out, nil
}

// tmdbSeriesID reports whether x is a TMDb series ID.
func tmdbSeriesID(x catalog.ExternalID) bool {
	return x.Provider == provTMDb && x.Kind == string(catalog.KindSeries)
}

type tmdbGroup struct {
	ID   string `json:"id"`
	Type int    `json:"type"`
}

// groups lists a series' episode groups.
func (t *tmdb) groups(ctx context.Context, s *tmdbSeries) ([]tmdbGroup, error) {
	var res struct {
		Results []tmdbGroup `json:"results"`
	}
	path := fmt.Sprintf("/tv/%d/episode_groups", s.ID)
	if err := t.get(ctx, path, nil, fixed(seriesTTL(s.ended())), &res); err != nil {
		return nil, err
	}
	return res.Results, nil
}

// groupOfType returns the series' only episode group of a type. It returns
// ErrNotFound when there are none or several. The first of several is often
// the wrong DVD order, so in that case the admin names one by ID instead.
func (t *tmdb) groupOfType(ctx context.Context, s *tmdbSeries, typ int) (string, error) {
	groups, err := t.groups(ctx, s)
	if err != nil {
		return "", err
	}
	var found []string
	for _, g := range groups {
		if g.Type == typ {
			found = append(found, g.ID)
		}
	}
	if len(found) != 1 {
		return "", ErrNotFound
	}
	return found[0], nil
}

// group lists an episode group's episodes. Each subgroup becomes a season,
// numbered by its order. In Absolute order, the subgroups run on as one
// season.
func (t *tmdb) group(ctx context.Context, s *tmdbSeries, gid string, o Ordering, lang string) ([]Episode, error) {
	type groupEpisode struct {
		ID      int    `json:"id"`
		Name    string `json:"name"`
		AirDate string `json:"air_date"`
		Order   int    `json:"order"`
	}
	type subgroup struct {
		Order    int            `json:"order"`
		Episodes []groupEpisode `json:"episodes"`
	}
	var res struct {
		Groups []subgroup `json:"groups"`
	}
	path := "/tv/episode_group/" + url.PathEscape(gid)
	if err := t.get(ctx, path, url.Values{"language": {lang}}, fixed(seriesTTL(s.ended())), &res); err != nil {
		return nil, err
	}
	slices.SortFunc(res.Groups, func(a, b subgroup) int { return a.Order - b.Order })
	var out []Episode
	for _, g := range res.Groups {
		slices.SortFunc(g.Episodes, func(a, b groupEpisode) int { return a.Order - b.Order })
		for _, e := range g.Episodes {
			if o == Absolute {
				out = append(out, episode(e.ID, 1, len(out)+1, e.Name, e.AirDate))
			} else {
				out = append(out, episode(e.ID, g.Order, e.Order+1, e.Name, e.AirDate))
			}
		}
	}
	return out, nil
}

// absoluteFromAired numbers the aired episodes from 1 across the series,
// leaving out specials. It is used for a series with no absolute episode
// group.
func (t *tmdb) absoluteFromAired(ctx context.Context, s *tmdbSeries, lang string) ([]Episode, error) {
	seasons, err := t.aired(ctx, s, lang)
	if err != nil {
		return nil, err
	}
	var out []Episode
	for _, sn := range seasons {
		if sn.SeasonNumber == 0 {
			continue
		}
		for _, e := range sn.Episodes {
			out = append(out, episode(e.ID, 1, len(out)+1, e.Name, e.AirDate))
		}
	}
	return out, nil
}

func episode(tmdbID, season, number int, title, airDate string) Episode {
	return Episode{
		ID:     catalog.ExternalID{Provider: provTMDb, Kind: string(catalog.KindEpisode), ID: strconv.Itoa(tmdbID)},
		Season: season, Number: number, Title: clean(title, maxTitle), AirDate: airDate,
	}
}
