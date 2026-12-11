package delivery

import (
	"github.com/mmcdole/kivo/internal/media"
)

// The subtitle codecs the server delivers, as ffmpeg names them.
const (
	webVTT   media.Codec = "webvtt"
	pgsCodec media.Codec = "hdmv_pgs_subtitle"
)

// decideSubtitle decides the selected subtitle track twice: as a play of
// the original file shows it, and as a stream or a download's conversion
// does. A delivery of stream or burn for the file means the file can't
// play. The burn subtitles setting and a fallback burn the track in,
// though a text track that isn't extracted goes in the stream as plain
// WebVTT until it is.
func (in Input) decideSubtitle() (forFile, forTarget TrackDecision) {
	s := in.Source.Subtitle
	if s == nil {
		return TrackDecision{}, TrackDecision{}
	}
	base := TrackDecision{Type: media.Subtitle, Track: s.Track, Index: s.Index, Selected: true}
	f, _ := s.Codec.SubtitleFormat()
	switch {
	case (in.Settings.BurnSubtitles || in.Fallback) && f.Text() && !s.ready(in.Target):
		base.Delivery, base.Codec, base.Reason = Stream, webVTT, ReasonSubtitlePreparing
		return base, base
	case in.Settings.BurnSubtitles:
		base.Delivery, base.Reason = Burn, ReasonBurnSubtitlesEnabled
		return base, base
	case in.Fallback:
		base.Delivery, base.Reason = Burn, ReasonFallback
		return base, base
	}
	target := Stream
	if in.Target == TargetFile {
		target = Conversion
	}
	forFile = in.subtitle(File, *s, true)
	if forFile.Delivery == Stream && in.Target == TargetStream && !in.Caps.streams() {
		forFile.Delivery = External // with no stream to carry it, the extraction is served as a file once it's made
		if in.Caps.DrawsTextFiles() {
			forFile.Codec = webVTT
		}
	}
	return forFile, in.subtitle(target, *s, true)
}

// subtitle decides a subtitle track for a play delivered as play: the
// original file, a stream or a download's conversion. A track shows
// without a new play when the client reads it from the played file, draws
// it as a ready file of its own, or takes it as a WebVTT rendition of the
// stream. A styled ASS track is drawn by a client that draws ASS and
// burned in for one that doesn't, and is plain WebVTT in the stream while
// it's prepared. A PGS track is its own file for a client that draws it.
//
// The selected track must show, so where another track would take a new
// play, it's burned in, or carried as plain WebVTT while it's prepared or
// when the client can't draw it from a file. Another track says why it
// takes a new play.
func (in Input) subtitle(play Mode, s SubtitleSource, selected bool) TrackDecision {
	t := TrackDecision{Type: media.Subtitle, Track: s.Track, Index: s.Index, Selected: selected}
	c, ready := in.subtitleCaps(s), s.ready(in.Target)
	f, _ := s.Codec.SubtitleFormat()
	why, unmet := ReasonSubtitleCodecUnsupported, (*Unmet)(nil)
	if play == File {
		why, unmet = c.unread()
	}
	deliver := func(d Mode, codec media.Codec, r Reason) TrackDecision {
		t.Delivery, t.Codec, t.Reason = d, codec, r
		return t
	}
	// newPlay is a track that can't show in this play: the selected one is
	// burned in, and another says why.
	newPlay := func(r Reason, u *Unmet) TrackDecision {
		if selected {
			t.Delivery = Burn
		}
		t.Reason, t.Unmet = r, u
		return t
	}
	switch {
	case play == File && c.inFile:
		return deliver(File, s.Codec, "")
	case f == media.ASS && c.externalASS && ready:
		return deliver(External, codecOf(media.ASS), "")
	case f == media.ASS && !s.OwnFile && ready:
		return newPlay(why, unmet) // styled, on a client that doesn't draw it
	case f == media.ASS && !s.OwnFile && selected:
		return deliver(Stream, webVTT, ReasonSubtitlePreparing)
	case f.Text():
		return in.textSubtitle(t, play, c, ready, why, unmet)
	case f == media.PGS && c.externalPGS && ready:
		return deliver(External, pgsCodec, "")
	case f == media.PGS && c.externalPGS:
		return newPlay(ReasonSubtitlePreparing, nil)
	}
	return newPlay(why, unmet)
}

// textSubtitle decides a plain text track, or an ASS track a play can't
// keep styled: a WebVTT rendition of a stream, or a plain text file of its
// own once it's ready. The selected track can always be carried as plain
// WebVTT, except in a stream that's ready to burn it in.
func (in Input) textSubtitle(t TrackDecision, play Mode, c subtitleCaps, ready bool, why Reason, unmet *Unmet) TrackDecision {
	deliver := func(d Mode, codec media.Codec, r Reason) TrackDecision {
		t.Delivery, t.Codec, t.Reason = d, codec, r
		return t
	}
	switch {
	case play == Stream && c.stream:
		return deliver(Stream, webVTT, "")
	case c.externalText && (ready || t.Selected && play != File):
		return deliver(External, webVTT, "")
	case !t.Selected && !ready:
		t.Reason = ReasonSubtitlePreparing
		return t
	case !t.Selected:
		return t
	case play == File && !c.externalText:
		t = deliver(Stream, webVTT, why)
		t.Unmet = unmet
		return t
	case play == File || !ready:
		return deliver(Stream, webVTT, ReasonSubtitlePreparing)
	case play == Conversion:
		return deliver(Stream, webVTT, ReasonSubtitleCodecUnsupported) // carried as a text track of the download's file
	}
	return deliver(Burn, "", ReasonSubtitleCodecUnsupported)
}

// subtitleCaps are what a client shows of one subtitle track.
type subtitleCaps struct {
	inFile       bool    // read from the played file
	fromFile     verdict // whether it's read from the played file, and why not
	stream       bool    // as a WebVTT rendition of the stream
	externalText bool    // a text track converted to a WebVTT file
	externalASS  bool    // an ASS file, drawn styled
	externalPGS  bool    // a PGS file
}

func (in Input) subtitleCaps(s SubtitleSource) subtitleCaps {
	c := subtitleCaps{
		fromFile:     verdict{why: ReasonSubtitleCodecUnsupported},
		stream:       in.Target == TargetStream && in.Caps.shows(webVTT, Stream),
		externalText: in.Caps.DrawsTextFiles(),
		externalASS:  in.Caps.shows("ass", External) || in.Caps.shows("ssa", External),
		externalPGS:  in.Caps.shows(pgsCodec, External),
	}
	if !s.OwnFile {
		c.fromFile = in.Caps.readsFromFile(s.Codec, containerNames(in.Source))
		c.inFile = c.fromFile.ok
	}
	return c
}

// unread is why a play of the file doesn't show the track from the file:
// the container, when the client reads its codec from other containers,
// and otherwise its codec.
func (c subtitleCaps) unread() (Reason, *Unmet) {
	if c.fromFile.why == ReasonContainerUnsupported {
		return c.fromFile.why, c.fromFile.unmet
	}
	return ReasonSubtitleCodecUnsupported, nil
}

// DrawsTextFiles reports whether a client draws text tracks as WebVTT
// files of their own.
func (c Capabilities) DrawsTextFiles() bool { return c.shows(webVTT, External) }

// codecOf is the codec a subtitle format is delivered as.
func codecOf(f media.SubtitleFormat) media.Codec {
	switch f {
	case media.ASS:
		return "ass"
	case media.PGS:
		return pgsCodec
	}
	return webVTT
}
