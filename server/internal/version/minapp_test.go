package version

import (
	"strings"
	"testing"
)

// A coordinated pre-1.0 cutover may require the app built alongside this server.
// The update check compares major, minor and patch, including for dev builds.
func TestMinApp(t *testing.T) {
	v, ok := parse(MinApp)
	if !ok || v.pre {
		t.Fatalf("MinApp %q isn't a release's major.minor.patch", MinApp)
	}
	current, _, _ := strings.Cut(Of("", ""), "-")
	if Newer(MinApp, current) {
		t.Errorf("MinApp %s exceeds the current build %s", MinApp, current)
	}
}
