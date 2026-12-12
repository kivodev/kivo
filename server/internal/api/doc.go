// Package api exposes HTTP and WebSocket, enforces authentication and access,
// and serves admin diagnostics. It runs no SQL and holds no domain rules, though a
// handler may combine reads from several services into one response.
//
// Start with api.go for routes and handlers.go for service dependencies.
// Playback and work endpoints live in playback.go and works.go. Their
// corresponding *_responses.go files map results to the wire format.
package api
