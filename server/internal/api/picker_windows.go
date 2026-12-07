package api

import "golang.org/x/sys/windows"

// pickerStarts returns where the library folder picker starts: the root of
// every drive, mapped network drives too.
func pickerStarts() []directory {
	drives, _ := windows.GetLogicalDrives()
	var out []directory
	for i := range 26 {
		if drives&(1<<i) != 0 {
			root := string(rune('A'+i)) + `:\`
			out = append(out, directory{Name: root, Path: root})
		}
	}
	return out
}
