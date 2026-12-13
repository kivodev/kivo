// Package tasks runs the server's background work. A scheduled task can
// also have direct requests, shown separately under On demand. Each task
// runs one function or works through a list of items
// read from the tables of the feature that owns it each time it looks for work.
// So the only record a task keeps of its own is how its last run ended.
package tasks
