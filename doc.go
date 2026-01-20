// Package trifle provides a pure Go TUI testing framework.
//
// Trifle is designed as a Go-native replacement for @microsoft/tui-test.
// It spawns programs in a PTY and provides terminal emulation for testing
// terminal user interfaces.
//
// # Quick Start
//
// Basic test structure:
//
//	func TestMyTUI(t *testing.T) {
//	    term, err := trifle.NewTerminal("myapp", []string{"--help"}, trifle.TerminalOptions{
//	        Rows: 24,
//	        Cols: 80,
//	    })
//	    if err != nil {
//	        t.Fatal(err)
//	    }
//	    defer term.Close()
//
//	    // Wait for text to appear
//	    locator := term.GetByText("Usage", trifle.WithFull())
//	    if err := locator.WaitVisible(5 * time.Second); err != nil {
//	        t.Fatal(err)
//	    }
//	}
//
// # Suite-Based Testing
//
// For organizing tests with shared configuration:
//
//	func TestFeature(t *testing.T) {
//	    suite := trifle.NewSuite(t).Use(trifle.TestConfig{
//	        Program: "myapp",
//	        Args:    []string{},
//	        Rows:    40,
//	        Cols:    100,
//	    })
//
//	    suite.Run("shows help", func(t *testing.T, term *trifle.Terminal) {
//	        time.Sleep(trifle.StartupDelay)
//	        term.Write("?")
//	        h := trifle.NewTestHelper(t, term)
//	        h.ExpectVisible("Commands:", trifle.WithFull())
//	    })
//	}
//
// # Terminal Input
//
// Sending input to the terminal:
//
//	term.Write("hello")           // Type text
//	term.Submit()                 // Press Enter
//	term.KeyUp()                  // Arrow up
//	term.KeyDown()                // Arrow down
//	term.KeyEscape()              // Escape
//	term.Write(trifle.CtrlN())    // Ctrl+N
//	term.Write(trifle.CtrlA())    // Ctrl+A
//
// # Assertions
//
// Finding and asserting text:
//
//	// Wait for text to be visible (substring match)
//	locator := term.GetByText("expected text", trifle.WithFull())
//	err := locator.WaitVisible(5 * time.Second)
//
//	// Check if text is currently visible
//	if locator.IsVisible() {
//	    // text is visible
//	}
//
//	// Using TestHelper
//	h := trifle.NewTestHelper(t, term)
//	h.ExpectVisible("expected text", trifle.WithFull())
//	h.MatchSnapshot("help-output.txt")
//
// # Snapshots
//
// Snapshot testing compares terminal output to saved files:
//
//	h := trifle.NewTestHelper(t, term)
//	h.MatchSnapshot("help-output.txt")
//
// Run tests with -update to create/update snapshots:
//
//	go test ./... -update
//
// # Platform Support
//
// Trifle uses PTY which requires Unix-like systems. For Windows compatibility:
//
//	func TestFeature(t *testing.T) {
//	    trifle.SkipOnWindows(t)
//	    // ... test code
//	}
//
// Or with suites:
//
//	suite.RunWhen(!trifle.IsWindows(), "creates file", func(t *testing.T, term *trifle.Terminal) {
//	    // ... test code
//	})
package trifle
