// Package mediaplan selects a version and tracks for a play or download,
// gathers source and device capabilities and asks delivery how to send them.
// A plan belongs to one request. OpenPlayback and ConvertDownload can revise it
// if an encoder fails, before the caller publishes the result.
package mediaplan
