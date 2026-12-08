// A play's inputs, its decision and the download qualities and stream ladder.

package playback

import (
	"cmp"
	"slices"

	"github.com/mmcdole/kivo/internal/id"
	"github.com/mmcdole/kivo/internal/media"
)

// Limit is the lowest bitrate cap that applies, and which one it is.
type Limit struct {
	MaxBitrate int    // in bits per second; zero means no cap
	Reason     Reason // clientQualityLimit, remoteQualityLimit or bandwidthLimit
}

// SourceTrack is a video or audio track of the version, with the catalog
// ID clients choose it by.
type SourceTrack struct {
	ID id.ID
	media.Track
}

// Source is the version being decided: its container, its tracks, and
// the ones selected.
type Source struct {
	Container string // as probed, such as "matroska,webm" or "mov,mp4,m4a,3gp,3g2,mj2"
	Ext       string // the first part's extension, lowercase, such as ".mkv"
	Bitrate   int
	Video     *SourceTrack // the video played; nil for audio alone
	Audio     *SourceTrack // the audio track selected
	// DefaultAudio means the selected audio track is the one a plain file
	// plays.
	DefaultAudio bool
	Subtitle     *SubtitleSource // the subtitle track selected; nil means off
	// Tracks are the version's video and audio tracks in the file's order,
	// cover art left out. Subtitles are its subtitle tracks, embedded and
	// then its subtitle files.
	Tracks    []SourceTrack
	Subtitles []SubtitleSource
	Remuxable bool // the container indexes keyframes no more than 20 s apart
}

// SubtitleSource is a subtitle track of the version.
type SubtitleSource struct {
	Track   id.ID       // the catalog track
	Index   int         // an embedded track's stream index; -1 for a subtitle file
	Codec   media.Codec // subrip, ass, webvtt, mov_text, hdmv_pgs_subtitle, dvd_subtitle
	OwnFile bool        // the track is a file next to the video, or one downloaded for it
	// Prepared means an embedded track's extraction is made and, for ASS,
	// every font it uses is ready to serve (the subtitles package's
	// Extracted). The client can then draw it from a file. Otherwise a play
	// carries a text track in the stream as plain WebVTT, and burns in a
	// PGS track.
	Prepared bool
}

// ready reports whether the track can be served as a file for the
// target. A download and its subtitles are prepared before the download is
// ready, so its tracks are decided as they will be once prepared.
func (s SubtitleSource) ready(t Target) bool { return s.OwnFile || s.Prepared || t == TargetFile }

// Input is everything Decide looks at.
type Input struct {
	Caps     Capabilities
	Settings Settings
	Limit    Limit
	Source   Source
	// Encoders are what a video transcode may be encoded on. H.264 is
	// always available, on the CPU if nothing else.
	Encoders []Encoder
	// Fallback means the play replaces one whose playback failed. Nothing
	// is played directly or copied. The video and audio are encoded, and a
	// selected subtitle is burned in rather than drawn by the client.
	Fallback bool
	Target   Target
	Quality  DownloadQuality // the quality of a download
	// DialogueBoost means the client asks for dialogue that's easier to
	// follow. The audio is encoded (media.AudioRendition's DialogueBoost)
	// and the video copied. Downloads and plays without video ignore it.
	DialogueBoost bool
}

// Encoder is a codec a device encodes, and whether that device also
// tone-maps HDR and draws subtitles.
type Encoder struct {
	Codec   media.Codec
	ToneMap bool
	BurnIn  bool
}

// does reports whether the encoder makes codec with the tone mapping and
// subtitle drawing a job needs.
func (e Encoder) does(codec media.Codec, toneMap, burnIn bool) bool {
	return e.Codec == codec && (e.ToneMap || !toneMap) && (e.BurnIn || !burnIn)
}

// Target is what the client is sent: a stream it plays as it arrives, or
// whole files it keeps to play offline.
type Target int

const (
	// TargetStream sends the original file unchanged, or HLS. It's the zero
	// value.
	TargetStream Target = iota
	// TargetFile sends whole files and never HLS. It's used for downloads.
	// The client gets the original, or a conversion to one MP4 file when
	// the original won't play or is larger than Quality's estimate. The
	// conversion copies what it can.
	TargetFile
)

// DownloadQuality is a download's quality: the tallest picture a
// conversion sends, its video's bitrate cap and the quality it aims for,
// and whether its audio is stereo. The zero value is the
// original, which converts only what the client can't play, the same as
// streaming.
type DownloadQuality struct {
	Name     string // original, high, standard
	Height   int
	Bitrate  int // the video's cap, in bits per second
	Fidelity media.Fidelity
	// Stereo means the audio is stereo AAC at the most stereoBitrate. Other
	// downloads keep 5.1 (downloadChannels).
	Stereo bool
}

// DownloadQualities are the qualities a video can be downloaded at, in the
// download menu's order. High is for any screen, and Standard for a phone.
var DownloadQualities = []DownloadQuality{
	{Name: "original"},
	{Name: "high", Height: 1080, Bitrate: 8_000_000},
	{Name: "standard", Height: 1080, Bitrate: 3_000_000, Fidelity: media.FidelityStandard, Stereo: true},
}

// DefaultDownloadQuality is the quality of a download that names none.
const DefaultDownloadQuality = "high"

// stereoBitrate is the most bitrate a Standard download's audio keeps
// rather than encodes, the most Apple's HLS spec gives stereo AAC.
const stereoBitrate = 160_000

// Migration (downloads): remove after every client has updated past this release.

// legacyQualities are the download qualities an earlier release offered,
// each by the quality it is now. A download asked for at one, by an
// earlier app, keeps working: 1080p-high and 1080p were 1080p, which High
// is; 720p and 480p were for saving space, which Standard is.
var legacyQualities = map[string]string{"1080p-high": "high", "1080p": "high", "720p": "standard", "480p": "standard"}

// DownloadQualityNamed returns a download quality by its name.
func DownloadQualityNamed(name string) (DownloadQuality, bool) {
	// Migration (downloads): remove after every client has updated past this release.
	name = cmp.Or(legacyQualities[name], name)
	i := slices.IndexFunc(DownloadQualities, func(q DownloadQuality) bool { return q.Name == name })
	if i < 0 {
		return DownloadQuality{}, false
	}
	return DownloadQualities[i], true
}

// downloadChannels is the fewest channels a download's audio may keep. The
// client mixes 5.1 down itself, and may later play the download on other
// speakers than the ones it reports now.
const downloadChannels = 6

// Delivery is how a play or one of its tracks reaches the client.
type Delivery string

const (
	DeliverFile Delivery = "file" // the original, or a track inside it
	// DeliverStream is HLS, or a track inside it. A subtitle in the stream
	// is a WebVTT rendition, which the play's job reads along with the
	// video or the stream reads from a file. For a download, it's a track
	// inside the conversion's file.
	DeliverStream     Delivery = "stream"
	DeliverExternal   Delivery = "external"   // a subtitle sent to the client as its own file
	DeliverBurn       Delivery = "burn"       // a subtitle rendered into the video
	DeliverNone       Delivery = "none"       // the subtitle choice off
	DeliverConversion Delivery = "conversion" // a download's MP4, once it's converted
)

// Method is how a play is shown: Direct Play, Direct Stream or Transcode.
// It's derived from the video, or without video from the audio.
type Method string

const (
	DirectPlay   Method = "directPlay"
	DirectStream Method = "directStream" // copied into a new container
	Transcode    Method = "transcode"
)

// TrackDecision is how one choice of a play shows: a track of the
// version, or the subtitle choice off. A selected track has a delivery,
// and a reason whenever it isn't delivered unchanged in the file. Any
// other choice has a delivery when the client can show it without a new
// play.
type TrackDecision struct {
	Type     media.TrackKind
	Track    id.ID // the catalog track, which clients identify it by; zero for off
	Index    int   // an embedded track's stream index; -1 for a subtitle file and for off
	Selected bool
	Delivery Delivery    // empty means choosing it starts a new play
	Codec    media.Codec // as delivered
	HDR      string      // a video's HDR as delivered: hdr10, hlg or dolbyVision; empty for SDR
	Reason   Reason
	Unmet    *Unmet // the capability that failed, when one did
	Video    *media.VideoRendition
	Audio    *media.AudioRendition
	// The next three fields apply to a video transcode. Accelerator is the
	// accelerator encoding it, empty for the CPU. Encoder is the encoder's
	// name. SoftwareReason says why the CPU is used when the server has an
	// accelerator. The service fills these in, because Decide doesn't
	// choose accelerators.
	Accelerator    media.Accelerator
	Encoder        string
	SoftwareReason Reason
}

// Transcoded reports whether a video or audio track is encoded rather
// than copied or played as it is.
func (t TrackDecision) Transcoded() bool {
	return t.Video != nil && t.Video.Codec != media.Copy || t.Audio != nil && t.Audio.Codec != media.Copy
}

// Method is the track's rung of the ladder: encoded, copied into a new
// container (a stream, or a download's conversion), or the file as it is.
func (t TrackDecision) Method() Method {
	switch {
	case t.Transcoded():
		return Transcode
	case t.Video != nil || t.Audio != nil:
		return DirectStream
	}
	return DirectPlay
}

// Decision is the whole play's plan.
type Decision struct {
	Delivery Delivery // file, stream, or for a download conversion
	// Tracks are every choice: the version's video, audio and subtitle
	// tracks in order, then subtitles off.
	Tracks   []TrackDecision
	Playable bool
	Refusal  Refusal // why the play isn't playable, when it isn't
	Unmet    *Unmet  // for RefuseFileUnplayable, the capability the file failed
	// DialogueBoost is the play's dialogue boost. It's nil when the play
	// can't boost its dialogue.
	DialogueBoost *DialogueBoost
}

// Selected returns the selected track of a kind, if there is one. The
// subtitle choice off isn't a selected subtitle.
func (d Decision) Selected(kind media.TrackKind) (TrackDecision, bool) {
	for _, t := range d.Tracks {
		if t.Type == kind && t.Selected && !t.Track.IsZero() {
			return t, true
		}
	}
	return TrackDecision{}, false
}

// Summary is the play's method as clients show it. It's the video's, so
// copied video with transcoded audio shows as Direct Stream. Without video,
// it's the audio's.
func (d Decision) Summary() Method {
	if v, ok := d.Selected(media.Video); ok {
		return v.Method()
	}
	if a, ok := d.Selected(media.Audio); ok {
		return a.Method()
	}
	return DirectPlay
}

// burned reports whether the play burns in its subtitle.
func (d Decision) burned() bool {
	s, ok := d.Selected(media.Subtitle)
	return ok && s.Delivery == DeliverBurn
}

// Rung is one of the quality menu's fixed qualities: a bitrate cap, and
// the height of a transcode at that cap.
type Rung struct {
	Bitrate int
	Height  int
}

// Ladder is the quality menu's fixed ladder, highest first. Every client
// shows these rungs.
func Ladder() []Rung {
	var out []Rung
	for _, b := range []int{20_000_000, 12_000_000, 8_000_000, 4_000_000, 2_000_000, 1_500_000, 720_000} {
		out = append(out, Rung{Bitrate: b, Height: heightFor(b)})
	}
	return out
}

// heightFor is the tallest picture worth sending at a bitrate cap, as the
// quality menu shows it, by Plex's ladder: 8 Mbps and up gets 1080p, 2 to
// 4 Mbps gets 720p, and 1.5 Mbps gets 480p. A zero cap means no cap.
func heightFor(bitrate int) int {
	switch {
	case bitrate == 0 || bitrate >= 8_000_000:
		return 1080
	case bitrate >= 2_000_000:
		return 720
	case bitrate >= 1_500_000:
		return 480
	}
	return 360
}

// bitrateFor is an uncapped transcode's bitrate. It's the top quality for
// the picture's height, but no more than 1.5 times the source's bitrate,
// since a re-encode can't add detail.
func bitrateFor(height, source int) int {
	b := 4_000_000
	switch {
	case height > 720:
		b = 20_000_000
	case height > 480:
		b = 8_000_000
	}
	if source > 0 {
		b = min(b, max(source*3/2, 4_000_000))
	}
	return b
}

// DialogueBoost describes a play's dialogue boost.
type DialogueBoost struct {
	Enabled bool
}
