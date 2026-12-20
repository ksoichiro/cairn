// Package version holds the build version of cairn.
package version

// Version is overridden at build time with
// -ldflags "-X github.com/ksoichiro/cairn/internal/version.Version=...".
var Version = "dev"
