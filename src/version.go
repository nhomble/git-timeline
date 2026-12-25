package main

import (
	"fmt"
	"runtime"
	"runtime/debug"
)

// version describes this build. Go records the version from the git tag or
// commit; it is "(devel)" when built without git metadata.
func version() string {
	v := "(devel)"
	if info, ok := debug.ReadBuildInfo(); ok && info.Main.Version != "" {
		v = info.Main.Version
	}
	return fmt.Sprintf("git-timeline %s (%s, %s/%s)", v, runtime.Version(), runtime.GOOS, runtime.GOARCH)
}
