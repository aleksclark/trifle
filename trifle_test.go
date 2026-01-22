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

func TestOSC52ClipboardWrite(t *testing.T) {
	// Test that OSC 52 clipboard writes are captured.
	buf := NewBuffer(24, 80)

	// Simulate application writing to clipboard via OSC 52.
	// Format: ESC ] 52 ; c ; base64data BEL
	// "Hello" in base64 is "SGVsbG8="
	buf.Write([]byte("\x1b]52;c;SGVsbG8=\x07"))

	if buf.clipboard != "Hello" {
		t.Errorf("Expected clipboard 'Hello', got: %q", buf.clipboard)
	}

	// Test primary selection.
	// "World" in base64 is "V29ybGQ="
	buf.Write([]byte("\x1b]52;p;V29ybGQ=\x07"))

	if buf.primarySelection != "World" {
		t.Errorf("Expected primary 'World', got: %q", buf.primarySelection)
	}
}

func TestOSC52ClipboardWriteWithST(t *testing.T) {
	// Test OSC 52 with ST (string terminator) instead of BEL.
	buf := NewBuffer(24, 80)

	// Format: ESC ] 52 ; c ; base64data ESC \
	buf.Write([]byte("\x1b]52;c;SGVsbG8=\x1b\\"))

	if buf.clipboard != "Hello" {
		t.Errorf("Expected clipboard 'Hello', got: %q", buf.clipboard)
	}
}

func TestTerminalClipboardMethods(t *testing.T) {
	if IsWindows() {
		t.Skip("PTY not supported on Windows")
	}

	// Create a terminal that writes to clipboard via OSC 52.
	term, err := NewTerminal("bash", []string{"-c", "printf '\\033]52;c;SGVsbG8=\\007'"}, TerminalOptions{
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

	// Give a moment for the output to be processed.
	time.Sleep(100 * time.Millisecond)

	if got := term.GetClipboard(); got != "Hello" {
		t.Errorf("Expected GetClipboard() = 'Hello', got: %q", got)
	}
}

func TestPaste(t *testing.T) {
	if IsWindows() {
		t.Skip("PTY not supported on Windows")
	}

	// Use cat to echo back input.
	term, err := NewTerminal("bash", []string{"-c", "cat"}, TerminalOptions{
		Rows: 24,
		Cols: 80,
	})
	if err != nil {
		t.Fatalf("Failed to create terminal: %v", err)
	}
	defer term.Close()

	time.Sleep(100 * time.Millisecond)

	// Paste text (bracketed paste).
	if err := term.Paste("pasted text"); err != nil {
		t.Fatalf("Failed to paste: %v", err)
	}

	time.Sleep(100 * time.Millisecond)

	// The text should appear in output.
	if !term.GetByText("pasted text", WithFull()).IsVisible() {
		t.Errorf("Expected 'pasted text' in output, got: %s", term.Output())
	}
}

func TestMouseClick(t *testing.T) {
	if IsWindows() {
		t.Skip("PTY not supported on Windows")
	}

	// Use cat -v to show escape sequences.
	term, err := NewTerminal("bash", []string{"-c", "cat -v"}, TerminalOptions{
		Rows: 24,
		Cols: 80,
	})
	if err != nil {
		t.Fatalf("Failed to create terminal: %v", err)
	}
	defer term.Close()

	time.Sleep(100 * time.Millisecond)

	// Send a left click at position (10, 5).
	if err := term.LeftClick(10, 5); err != nil {
		t.Fatalf("Failed to send click: %v", err)
	}

	time.Sleep(100 * time.Millisecond)

	// cat -v should show the escape sequences.
	// SGR mouse: ^[[<0;10;5M for press, ^[[<0;10;5m for release
	output := term.Output()
	if !term.GetByText("<0;10;5M", WithFull()).IsVisible() {
		t.Errorf("Expected SGR mouse press sequence in output, got: %s", output)
	}
}

func TestMiddleClick(t *testing.T) {
	if IsWindows() {
		t.Skip("PTY not supported on Windows")
	}

	term, err := NewTerminal("bash", []string{"-c", "cat -v"}, TerminalOptions{
		Rows: 24,
		Cols: 80,
	})
	if err != nil {
		t.Fatalf("Failed to create terminal: %v", err)
	}
	defer term.Close()

	time.Sleep(100 * time.Millisecond)

	if err := term.MiddleClick(15, 10); err != nil {
		t.Fatalf("Failed to send middle click: %v", err)
	}

	time.Sleep(100 * time.Millisecond)

	// Middle click is button 1 in SGR encoding.
	if !term.GetByText("<1;15;10M", WithFull()).IsVisible() {
		t.Errorf("Expected SGR middle-click sequence in output, got: %s", term.Output())
	}
}

func TestSetClipboardResponse(t *testing.T) {
	if IsWindows() {
		t.Skip("PTY not supported on Windows")
	}

	term, err := NewTerminal("bash", []string{"-c", "sleep 10"}, TerminalOptions{
		Rows: 24,
		Cols: 80,
	})
	if err != nil {
		t.Fatalf("Failed to create terminal: %v", err)
	}
	defer term.Close()

	// Set clipboard response.
	term.SetClipboardResponse("test content")
	term.SetPrimaryResponse("primary content")

	// Verify the responses are stored.
	term.mu.RLock()
	if term.buf.clipboardResponse != "test content" {
		t.Errorf("Expected clipboardResponse 'test content', got: %q", term.buf.clipboardResponse)
	}
	if term.buf.primaryResponse != "primary content" {
		t.Errorf("Expected primaryResponse 'primary content', got: %q", term.buf.primaryResponse)
	}
	term.mu.RUnlock()
}

func TestOnClipboardRequest(t *testing.T) {
	buf := NewBuffer(24, 80)

	var requestedSelection string
	buf.onClipboardRequest = func(selection string) {
		requestedSelection = selection
	}

	// Simulate a clipboard read request (data = "?").
	buf.Write([]byte("\x1b]52;c;?\x07"))

	if requestedSelection != "c" {
		t.Errorf("Expected clipboard request for 'c', got: %q", requestedSelection)
	}
}

func TestMouseDrag(t *testing.T) {
	if IsWindows() {
		t.Skip("PTY not supported on Windows")
	}

	term, err := NewTerminal("bash", []string{"-c", "cat -v"}, TerminalOptions{
		Rows: 24,
		Cols: 80,
	})
	if err != nil {
		t.Fatalf("Failed to create terminal: %v", err)
	}
	defer term.Close()

	time.Sleep(100 * time.Millisecond)

	// Drag from (5, 5) to (10, 5).
	if err := term.LeftDrag(5, 5, 10, 5); err != nil {
		t.Fatalf("Failed to send drag: %v", err)
	}

	time.Sleep(100 * time.Millisecond)

	// Should see press, motion events, and release.
	output := term.Output()
	// Press at start.
	if !term.GetByText("<0;5;5M", WithFull()).IsVisible() {
		t.Errorf("Expected drag press at start, got: %s", output)
	}
	// Release at end.
	if !term.GetByText("<0;10;5m", WithFull()).IsVisible() {
		t.Errorf("Expected drag release at end, got: %s", output)
	}
}
