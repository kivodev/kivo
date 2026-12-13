// Package identify decides which work each version is. It decides from
// folder and file names, NFO files and provider searches.
//
// Its task identifies the folders of the files a scan probed, and of the
// files sent back to be identified again. It takes one folder at a time,
// classifies the folder's files into units, and resolves each unit.
// FixMatch, Unmatch and EditWork's ordering re-identify a root work on an
// admin's request.
//
// identifyUnit is the entry point for one unit. provisional.go makes files
// playable before lookup. stored.go compares the decision with the current
// match and placements.
// resolve.go chooses the source, title_search.go finds candidates and episodes.go
// plans version placement. commit.go applies the plan in one transaction.
//
// The package writes only its match decisions. Works, versions and watch
// state change through catalog and userstate. Its queries read catalog's
// tables directly, to get the placements and file states it decides from.
package identify
