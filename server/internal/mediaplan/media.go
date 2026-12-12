package mediaplan

import (
	"path/filepath"
	"strings"
	"time"

	"github.com/mmcdole/kivo/internal/catalog"
)

// Media is the answer to a media request. It's either a file to serve
// with range requests or bytes made for the request, with a MIME type.
type Media struct {
	Path string // the file to serve from disk, when set
	Data []byte // the bytes to serve when Path is empty
	Type string
	// ETag is a download part's strong ETag, so a transfer can resume by
	// range. It's empty for a play's media.
	ETag string
}

// MIMEType is a file's MIME type by its probed container. ffprobe names
// MKV and WebM alike, and MP4 video and audio alike, so the extension tells
// them apart.
func MIMEType(container, name string) string {
	first, _, _ := strings.Cut(container, ",")
	ext := strings.ToLower(filepath.Ext(name))
	switch first {
	case "matroska":
		if ext == ".webm" {
			return "video/webm"
		}
		return "video/x-matroska"
	case "mov":
		if ext == ".m4b" || ext == ".m4a" {
			return "audio/mp4"
		}
		return "video/mp4"
	case "mp3":
		return "audio/mpeg"
	case "aac":
		return "audio/aac"
	case "flac":
		return "audio/flac"
	case "ogg":
		return "audio/ogg"
	case "mpegts":
		return "video/mp2t"
	case "avi":
		return "video/x-msvideo"
	}
	return "application/octet-stream"
}

// Duration is a version's length, the sum of its parts' durations.
func Duration(parts []catalog.File) time.Duration {
	var total time.Duration
	for _, f := range parts {
		total += f.Probe.Duration
	}
	return total
}
