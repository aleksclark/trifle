package trifle

import (
	"testing"
	"time"
)

func TestTerminalEcho(t *testing.T) {
	if IsWindows() {
		t.Skip("PTY not supported on Windows")
	}

	term, err := NewTerminal("bash", []string{"-c", "echo 'Hello, World!'"}, TerminalOptions{
		Rows: 24,
		Cols: 80,
	})
	if err != nil {
		t.Fatalf("Failed to create terminal: %v", err)
	}
	defer term.Close()

	// Wait for the command to complete.
	if err := term.WaitWithTimeout(5 * time.Second); err != nil {
		t.Fatalf("Process did not exit: %v", err)
	}

	// Check output contains our text.
	if !term.GetByText("Hello, World!", WithFull()).IsVisible() {
		t.Errorf("Expected 'Hello, World!' in output, got: %s", term.Output())
	}
}

func TestTerminalInteractive(t *testing.T) {
	if IsWindows() {
		t.Skip("PTY not supported on Windows")
	}

	// Use cat as a simple interactive program.
	term, err := NewTerminal("bash", []string{"-c", "read line; echo \"You said: $line\""}, TerminalOptions{
		Rows: 24,
		Cols: 80,
	})
	if err != nil {
		t.Fatalf("Failed to create terminal: %v", err)
	}
	defer term.Close()

	// Give it a moment to start.
	time.Sleep(100 * time.Millisecond)

	// Send input.
	if err := term.Write("test input"); err != nil {
		t.Fatalf("Failed to write: %v", err)
	}
	if err := term.Submit(); err != nil {
		t.Fatalf("Failed to submit: %v", err)
	}

	// Wait for completion.
	if err := term.WaitWithTimeout(5 * time.Second); err != nil {
		t.Fatalf("Process did not exit: %v", err)
	}

	// Check output.
	locator := term.GetByText("You said: test input", WithFull())
	if !locator.IsVisible() {
		t.Errorf("Expected response in output, got: %s", term.Output())
	}
}

func TestBuffer(t *testing.T) {
	buf := NewBuffer(24, 80)

	// Test basic character writing.
	buf.Write([]byte("Hello"))
	output := buf.String()
	if output[:5] != "Hello" {
		t.Errorf("Expected 'Hello', got: %q", output[:5])
	}

	// Test cursor movement.
	buf.Write([]byte("\x1b[1;1H")) // Move to 1,1.
	buf.Write([]byte("X"))
	cells := buf.GetCells()
	if cells[0][0] != "X" {
		t.Errorf("Expected 'X' at 0,0, got: %q", cells[0][0])
	}

	// Test clear screen.
	buf.Write([]byte("\x1b[2J")) // Clear screen.
	for _, row := range buf.GetCells() {
		for _, cell := range row {
			if cell != " " {
				t.Errorf("Expected space, got: %q", cell)
			}
		}
	}
}

func TestLocator(t *testing.T) {
	if IsWindows() {
		t.Skip("PTY not supported on Windows")
	}

	term, err := NewTerminal("bash", []string{"-c", "echo 'Line 1'; echo 'Line 2'; echo 'Special Text Here'"}, TerminalOptions{
		Rows: 24,
		Cols: 80,
	})
	if err != nil {
		t.Fatalf("Failed to create terminal: %v", err)
	}
	defer term.Close()

	if err := term.WaitWithTimeout(5 * time.Second); err != nil {
		t.Fatalf("Process did not exit: %v", err)
	}

	// Test full match (substring).
	if !term.GetByText("Special", WithFull()).IsVisible() {
		t.Error("Expected 'Special' to be visible with full match")
	}

	// Test without full (line match).
	if !term.GetByText("Line 1", WithFull()).IsVisible() {
		t.Error("Expected 'Line 1' to be visible")
	}
}

func TestSuite(t *testing.T) {
	if IsWindows() {
		t.Skip("PTY not supported on Windows")
	}

	suite := NewSuite(t).Use(TestConfig{
		Program: "bash",
		Args:    []string{"-c", "echo 'Suite Test'"},
		Rows:    24,
		Cols:    80,
	})

	suite.Run("outputs expected text", func(t *testing.T, term *Terminal) {
		if err := term.WaitWithTimeout(5 * time.Second); err != nil {
			t.Fatalf("Process did not exit: %v", err)
		}

		h := NewTestHelper(t, term)
		h.ExpectVisible("Suite Test", WithFull())
	})
}

func TestWaitVisible(t *testing.T) {
	if IsWindows() {
		t.Skip("PTY not supported on Windows")
	}

	// Program that outputs text after a delay.
	term, err := NewTerminal("bash", []string{"-c", "sleep 0.5; echo 'Delayed Output'"}, TerminalOptions{
		Rows: 24,
		Cols: 80,
	})
	if err != nil {
		t.Fatalf("Failed to create terminal: %v", err)
	}
	defer term.Close()

	// Wait for the delayed text.
	locator := term.GetByText("Delayed Output", WithFull())
	if err := locator.WaitVisible(3 * time.Second); err != nil {
		t.Errorf("Expected delayed text to become visible: %v", err)
	}
}
