// Package downloads prepares and serves offline media. A request stores
// its selected version and tracks in SQLite. Background tasks resume queued
// downloads after restart, prepare their files and prune expired results.
// Lists are scoped to the requesting session. File access checks ownership
// and current permissions.
package downloads
