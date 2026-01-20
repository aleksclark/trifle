package trifle

import (
	"flag"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

var updateSnapshots = flag.Bool("update", false, "update snapshot files")

// Common timing constants.
const (
	StartupDelay      = 3 * time.Second
	DialogTransition  = 500 * time.Millisecond
	InputDelay        = 200 * time.Millisecond
	FileWatchDelay    = 1 * time.Second
	DefaultAssertWait = 5 * time.Second
)

// TestConfig holds configuration for a test suite.
type TestConfig struct {
	Program     string
	Args        []string
	Rows        int
	Cols        int
	Env         []string
	Timeout     time.Duration
	StartupWait time.Duration
}

// DefaultTestConfig returns sensible defaults for testing.
func DefaultTestConfig() TestConfig {
	return TestConfig{
		Rows:        24,
		Cols:        80,
		Timeout:     30 * time.Second,
		StartupWait: 3 * time.Second,
	}
}

// Suite represents a test suite with shared configuration.
type Suite struct {
	mu     sync.Mutex
	config TestConfig
	t      *testing.T
}

// NewSuite creates a new test suite.
func NewSuite(t *testing.T) *Suite {
	return &Suite{t: t, config: DefaultTestConfig()}
}

// Use configures the suite. Chainable.
func (s *Suite) Use(config TestConfig) *Suite {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.config = s.config.merge(config)
	return s
}

func (c TestConfig) merge(other TestConfig) TestConfig {
	if other.Program != "" {
		c.Program = other.Program
	}
	if other.Args != nil {
		c.Args = other.Args
	}
	if other.Rows > 0 {
		c.Rows = other.Rows
	}
	if other.Cols > 0 {
		c.Cols = other.Cols
	}
	if other.Env != nil {
		c.Env = other.Env
	}
	if other.Timeout > 0 {
		c.Timeout = other.Timeout
	}
	if other.StartupWait > 0 {
		c.StartupWait = other.StartupWait
	}
	return c
}

// Config returns a copy of the current configuration.
func (s *Suite) Config() TestConfig {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.config
}

// Run executes a test function with a terminal.
func (s *Suite) Run(name string, fn func(t *testing.T, term *Terminal)) {
	s.t.Run(name, func(t *testing.T) {
		config := s.Config()
		if config.Program == "" {
			t.Fatal("No program configured. Use suite.Use() to configure.")
		}

		term, err := NewTerminal(config.Program, config.Args, TerminalOptions{
			Rows: config.Rows,
			Cols: config.Cols,
			Env:  config.Env,
		})
		if err != nil {
			t.Fatalf("Failed to create terminal: %v", err)
		}
		t.Cleanup(func() {
			if err := term.Close(); err != nil {
				t.Logf("Warning: terminal cleanup error: %v", err)
			}
		})

		fn(t, term)
	})
}

// RunWhen runs a test only if condition is true.
func (s *Suite) RunWhen(condition bool, name string, fn func(t *testing.T, term *Terminal)) {
	if !condition {
		s.t.Run(name, func(t *testing.T) { t.Skip("condition not met") })
		return
	}
	s.Run(name, fn)
}

// TestHelper provides assertion helpers for testing terminals.
type TestHelper struct {
	t    *testing.T
	term *Terminal
}

// NewTestHelper creates a new test helper.
func NewTestHelper(t *testing.T, term *Terminal) *TestHelper {
	return &TestHelper{t: t, term: term}
}

// ExpectVisible asserts that text is visible within the default timeout.
func (h *TestHelper) ExpectVisible(text string, opts ...LocatorOption) {
	h.t.Helper()
	h.ExpectVisibleWithTimeout(text, DefaultAssertWait, opts...)
}

// ExpectVisibleWithTimeout asserts that text is visible within the given timeout.
func (h *TestHelper) ExpectVisibleWithTimeout(text string, timeout time.Duration, opts ...LocatorOption) {
	h.t.Helper()
	if err := h.term.GetByText(text, opts...).WaitVisible(timeout); err != nil {
		h.t.Errorf("Expected %q to be visible: %v", text, err)
	}
}

// ExpectNotVisible asserts that text is not visible.
func (h *TestHelper) ExpectNotVisible(text string, opts ...LocatorOption) {
	h.t.Helper()
	if h.term.GetByText(text, opts...).IsVisible() {
		h.t.Errorf("Expected %q to NOT be visible, but it was", text)
	}
}

// ExpectMatches asserts that the terminal output contains the pattern.
func (h *TestHelper) ExpectMatches(pattern string) {
	h.t.Helper()
	output := h.term.Output()
	if !strings.Contains(output, pattern) {
		h.t.Errorf("Expected output to contain %q, got: %s", pattern, truncateString(output, 500))
	}
}

// MatchSnapshot compares terminal output to a snapshot file.
func (h *TestHelper) MatchSnapshot(name string) {
	h.t.Helper()

	snapshot := h.term.Snapshot()
	snapshotDir := filepath.Join("testdata", "snapshots")
	snapshotFile := filepath.Join(snapshotDir, name)

	if *updateSnapshots {
		if err := os.MkdirAll(snapshotDir, 0o755); err != nil {
			h.t.Fatalf("Failed to create snapshot directory: %v", err)
		}
		if err := os.WriteFile(snapshotFile, []byte(snapshot), 0o644); err != nil {
			h.t.Fatalf("Failed to write snapshot: %v", err)
		}
		h.t.Logf("Updated snapshot: %s", snapshotFile)
		return
	}

	expected, err := os.ReadFile(snapshotFile)
	if err != nil {
		h.t.Fatalf("Failed to read snapshot %s: %v (run with -update to create)", snapshotFile, err)
	}

	if snapshot != string(expected) {
		h.t.Errorf("Snapshot mismatch for %s.\nExpected:\n%s\n\nActual:\n%s",
			name, string(expected), snapshot)
	}
}

// Wait pauses for a duration.
func (h *TestHelper) Wait(d time.Duration) { time.Sleep(d) }

// WaitForStartup waits for the TUI to initialize.
func (h *TestHelper) WaitForStartup() { time.Sleep(StartupDelay) }

// Assertions provides a fluent API for terminal assertions.
type Assertions struct {
	t    *testing.T
	term *Terminal
}

// Expect returns an Assertions instance for fluent assertions.
func Expect(t *testing.T, term *Terminal) *Assertions {
	return &Assertions{t: t, term: term}
}

// ToHaveText asserts that the terminal contains the given text.
func (a *Assertions) ToHaveText(text string) *Assertions {
	a.t.Helper()
	if !strings.Contains(a.term.Output(), text) {
		a.t.Errorf("Expected terminal to contain %q", text)
	}
	return a
}

// ToBeVisible waits for text to be visible.
func (a *Assertions) ToBeVisible(text string, timeout ...time.Duration) *Assertions {
	a.t.Helper()
	to := DefaultAssertWait
	if len(timeout) > 0 {
		to = timeout[0]
	}
	if err := a.term.GetByText(text, WithFull()).WaitVisible(to); err != nil {
		a.t.Errorf("Expected %q to be visible: %v", text, err)
	}
	return a
}

// RequireVisible asserts that text is visible, failing immediately if not.
func RequireVisible(t *testing.T, term *Terminal, text string, timeout time.Duration, opts ...LocatorOption) {
	t.Helper()
	if err := term.GetByText(text, opts...).WaitVisible(timeout); err != nil {
		t.Fatalf("Required %q to be visible: %v", text, err)
	}
}

// WaitFor polls until condition returns true or timeout.
func WaitFor(timeout time.Duration, condition func() bool) error {
	return poll(timeout, 50*time.Millisecond, condition)
}

// OutputContains returns true if the terminal output contains the substring.
func OutputContains(term *Terminal, substr string) bool {
	return strings.Contains(term.Output(), substr)
}

// GetTerminalOutput returns the terminal output as a string.
func GetTerminalOutput(term *Terminal) string {
	return term.Output()
}
