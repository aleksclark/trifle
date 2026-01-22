package trifle

import (
	"os"
	"path/filepath"
	"testing"
)

// Control key constants.
const (
	ctrlA = "\x01"
	ctrlC = "\x03"
	ctrlD = "\x04"
	ctrlE = "\x05"
	ctrlK = "\x0b"
	ctrlL = "\x0c"
	ctrlM = "\x0d"
	ctrlN = "\x0e"
	ctrlP = "\x10"
)

// Control character functions.
func CtrlA() string  { return ctrlA }
func CtrlC() string  { return ctrlC }
func CtrlD() string  { return ctrlD }
func CtrlE() string  { return ctrlE }
func CtrlK() string  { return ctrlK }
func CtrlL() string  { return ctrlL }
func CtrlM() string  { return ctrlM }
func CtrlN() string  { return ctrlN }
func CtrlP() string  { return ctrlP }
func Escape() string { return keyEscape }

// ControlKey returns the ASCII control character for a key (a-z or A-Z).
func ControlKey(key rune) string {
	if key >= 'a' && key <= 'z' {
		return string(rune(key - 'a' + 1))
	}
	if key >= 'A' && key <= 'Z' {
		return string(rune(key - 'A' + 1))
	}
	return ""
}

// SkipOnWindows skips the test if running on Windows.
func SkipOnWindows(t *testing.T) {
	t.Helper()
	if IsWindows() {
		t.Skip("Skipping on Windows")
	}
}

// IsWindows returns true if running on Windows.
func IsWindows() bool {
	return os.PathSeparator == '\\'
}

// BinaryPath resolves a binary path for testing.
func BinaryPath(envVar, relativePath string) string {
	if path := os.Getenv(envVar); path != "" {
		return path
	}
	cwd, err := os.Getwd()
	if err != nil {
		return relativePath
	}
	return filepath.Join(cwd, relativePath)
}

// MustEnv returns the value of an environment variable or fails the test.
func MustEnv(t *testing.T, key string) string {
	t.Helper()
	val := os.Getenv(key)
	if val == "" {
		t.Fatalf("Required environment variable %s not set", key)
	}
	return val
}

// CreateTempDir creates a temporary directory for tests.
func CreateTempDir(t *testing.T) string {
	t.Helper()
	return t.TempDir()
}

// Require is unused but kept for API compatibility.
type Require struct {
	t    *testing.T
	term *Terminal
}
