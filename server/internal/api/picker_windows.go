package api

import (
	"golang.org/x/sys/windows"

	"github.com/mmcdole/kivo/internal/api/internal/gen"
)

// pickerStarts returns where the library folder picker starts: the root of
// every drive, mapped network drives too.
func pickerStarts() []gen.Directory {
	drives, _ := windows.GetLogicalDrives()
	out := []gen.Directory{}
	for i := range 26 {
		if drives&(1<<i) != 0 {
			root := string(rune('A'+i)) + `:\`
			out = append(out, gen.Directory{Name: root, Path: root})
		}
	}
	return out
}
