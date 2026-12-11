// Command server runs the Pavo blog API.
package main

import (
	"os"

	"github.com/liomix/pavo-server/internal/server"
)

// Build metadata, injected by `mise run build` through -ldflags.
//
// It lives in main on purpose: the linker flags stay the short `-X main.version`
// form, and server.Main receives the values instead of reaching for package
// state. A stale build therefore cannot disagree with itself about its version.
var (
	version   = "dev"
	commit    = "none"
	buildTime = "unknown"
)

func main() {
	os.Exit(server.Main(version, commit, buildTime))
}
