// Package delivery decides how to send a media source to a client.
//
// Decide takes the selected tracks, client capabilities, available encoders
// and quality limits. It tries the original file first, then copying tracks
// into a new container, then encoding what the client cannot play. The
// decision explains each track's delivery or why the source was refused.
//
// Callers gather the facts and run the resulting play or download. Decisions
// require no storage, running session, hardware probe or clock.
package delivery
