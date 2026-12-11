// Package playback runs plays, prepares downloads and authorizes requests
// for their media. Service owns live plays and Downloads owns downloads.
// Both use the same planner to select a version and tracks, ask delivery
// how to send them and choose an accelerator. Playback saves watch progress
// through userstate.
package playback
