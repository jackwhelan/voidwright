//go:build !js

package store

// The driver does not build for browsers, where solo keeps its save with LocalStore.
import _ "modernc.org/sqlite"
