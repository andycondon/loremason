// Package version holds the loremason version every binary prints and
// compares with a workspace's.
package version

// Loremason is the version every binary prints and compares with the
// workspace's. Release builds may override it with
// -ldflags "-X github.com/andycondon/loremason/internal/version.Loremason=…".
var Loremason = "0.0.1"
