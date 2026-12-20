// Package version holds the build version of the server.
package version

// Version is the server version. Release builds may override it with
// -ldflags "-X github.com/pretendgineering/famlogic/server/internal/version.Version=...".
var Version = "1.0.0-alpha.0"

// String returns the version line printed by `famlogic --version`.
func String() string {
	return "famlogic " + Version
}
