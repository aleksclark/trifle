// Package trifle provides a Go-native TUI testing framework.
// It spawns programs in a PTY and provides terminal emulation for testing.
package trifle

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"io"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/creack/pty"
)

// Terminal represents a PTY-connected terminal emulator for testing TUI apps.
type Terminal struct {
	mu sync.RWMutex

	cmd    *exec.Cmd
	pty    *os.File
	buf    *Buffer
	done   chan struct{}
	err    error
	rows   int
	cols   int
	env    []string
	exited bool
}

// TerminalOptions configures the terminal.
type TerminalOptions struct {
	Rows int
	Cols int
	Env  []string
}

// DefaultTerminalOptions returns sensible defaults.
func DefaultTerminalOptions() TerminalOptions {
	return TerminalOptions{
		Rows: 24,
		Cols: 80,
	}
}

// NewTerminal spawns a program in a PTY and returns a Terminal for testing.
func NewTerminal(program string, args []string, opts TerminalOptions) (*Terminal, error) {
	opts = opts.withDefaults()

	cmd := exec.Command(program, args...)
	cmd.Env = append(os.Environ(), opts.Env...)
	cmd.Env = append(cmd.Env, "TERM=xterm-256color")

	ptmx, err := pty.StartWithSize(cmd, &pty.Winsize{
		Rows: uint16(opts.Rows),
		Cols: uint16(opts.Cols),
	})
	if err != nil {
		return nil, fmt.Errorf("failed to start pty: %w", err)
	}

	t := &Terminal{
		cmd:  cmd,
		pty:  ptmx,
		buf:  NewBuffer(opts.Rows, opts.Cols),
		done: make(chan struct{}),
		rows: opts.Rows,
		cols: opts.Cols,
		env:  opts.Env,
	}

	go t.readLoop()
	go t.waitLoop()

	return t, nil
}

func (opts TerminalOptions) withDefaults() TerminalOptions {
	if opts.Rows == 0 {
		opts.Rows = 24
	}
	if opts.Cols == 0 {
		opts.Cols = 80
	}
	return opts
}

func (t *Terminal) readLoop() {
	buf := make([]byte, 4096)
	for {
		n, err := t.pty.Read(buf)
		if err != nil {
			if err != io.EOF {
				t.mu.Lock()
				if t.err == nil {
					t.err = err
				}
				t.mu.Unlock()
			}
			return
		}
		if n > 0 {
			t.mu.Lock()
			t.buf.Write(buf[:n])
			t.mu.Unlock()
		}
	}
}

func (t *Terminal) waitLoop() {
	t.err = t.cmd.Wait()
	t.mu.Lock()
	t.exited = true
	t.mu.Unlock()
	close(t.done)
}

// Write sends data to the terminal.
func (t *Terminal) Write(data string) error {
	_, err := t.pty.Write([]byte(data))
	return err
}

// Submit sends data followed by Enter.
func (t *Terminal) Submit(data ...string) error {
	if len(data) > 0 {
		if err := t.Write(data[0]); err != nil {
			return err
		}
	}
	return t.Write("\r")
}

// sendKey sends a key sequence n times.
func (t *Terminal) sendKey(seq string, count ...int) error {
	n := 1
	if len(count) > 0 {
		n = count[0]
	}
	for range n {
		if err := t.Write(seq); err != nil {
			return err
		}
	}
	return nil
}

// Key sequences for special keys.
const (
	keyUp        = "\x1b[A"
	keyDown      = "\x1b[B"
	keyRight     = "\x1b[C"
	keyLeft      = "\x1b[D"
	keyEscape    = "\x1b"
	keyDelete    = "\x1b[3~"
	keyBackspace = "\x7f"
	keyCtrlC     = "\x03"
	keyCtrlD     = "\x04"
)

// KeyUp sends an up arrow key press.
func (t *Terminal) KeyUp(count ...int) error { return t.sendKey(keyUp, count...) }

// KeyDown sends a down arrow key press.
func (t *Terminal) KeyDown(count ...int) error { return t.sendKey(keyDown, count...) }

// KeyLeft sends a left arrow key press.
func (t *Terminal) KeyLeft(count ...int) error { return t.sendKey(keyLeft, count...) }

// KeyRight sends a right arrow key press.
func (t *Terminal) KeyRight(count ...int) error { return t.sendKey(keyRight, count...) }

// KeyEscape sends an escape key press.
func (t *Terminal) KeyEscape(count ...int) error { return t.sendKey(keyEscape, count...) }

// KeyDelete sends a delete key press.
func (t *Terminal) KeyDelete(count ...int) error { return t.sendKey(keyDelete, count...) }

// KeyBackspace sends a backspace key press.
func (t *Terminal) KeyBackspace(count ...int) error { return t.sendKey(keyBackspace, count...) }

// KeyCtrlC sends Ctrl+C.
func (t *Terminal) KeyCtrlC() error { return t.Write(keyCtrlC) }

// KeyCtrlD sends Ctrl+D.
func (t *Terminal) KeyCtrlD() error { return t.Write(keyCtrlD) }

// Resize changes the terminal size.
func (t *Terminal) Resize(cols, rows int) error {
	t.mu.Lock()
	defer t.mu.Unlock()

	if err := pty.Setsize(t.pty, &pty.Winsize{
		Rows: uint16(rows),
		Cols: uint16(cols),
	}); err != nil {
		return err
	}

	t.rows = rows
	t.cols = cols
	t.buf.Resize(rows, cols)
	return nil
}

// GetBuffer returns the current terminal buffer content as a 2D slice.
func (t *Terminal) GetBuffer() [][]string {
	t.mu.RLock()
	defer t.mu.RUnlock()
	return t.buf.GetCells()
}

// GetViewableBuffer returns only the visible viewport content.
func (t *Terminal) GetViewableBuffer() [][]string {
	t.mu.RLock()
	defer t.mu.RUnlock()
	return t.buf.GetViewableCells()
}

// Output returns the terminal content as a single string.
func (t *Terminal) Output() string {
	t.mu.RLock()
	defer t.mu.RUnlock()
	return t.buf.String()
}

// GetCursor returns the current cursor position.
func (t *Terminal) GetCursor() (x, y int) {
	t.mu.RLock()
	defer t.mu.RUnlock()
	return t.buf.cursor.x, t.buf.cursor.y
}

// Kill terminates the program.
func (t *Terminal) Kill() error {
	if t.cmd.Process != nil {
		return t.cmd.Process.Kill()
	}
	return nil
}

// Close terminates and cleans up the terminal.
func (t *Terminal) Close() error {
	_ = t.Kill()
	_ = t.pty.Close()

	select {
	case <-t.done:
	case <-time.After(5 * time.Second):
		return fmt.Errorf("timeout waiting for process to exit")
	}

	return nil
}

// Wait waits for the program to exit.
func (t *Terminal) Wait() error {
	<-t.done
	return t.err
}

// WaitWithTimeout waits for the program to exit with a timeout.
func (t *Terminal) WaitWithTimeout(timeout time.Duration) error {
	select {
	case <-t.done:
		return t.err
	case <-time.After(timeout):
		return fmt.Errorf("timeout waiting for process to exit")
	}
}

// Done returns a channel that is closed when the program exits.
func (t *Terminal) Done() <-chan struct{} {
	return t.done
}

// Exited returns true if the process has exited.
func (t *Terminal) Exited() bool {
	t.mu.RLock()
	defer t.mu.RUnlock()
	return t.exited
}

// Snapshot returns the current terminal state as a snapshot string.
func (t *Terminal) Snapshot() string {
	t.mu.RLock()
	defer t.mu.RUnlock()

	var buf bytes.Buffer
	for _, row := range t.buf.GetViewableCells() {
		line := strings.Join(row, "")
		buf.WriteString(strings.TrimRight(line, " "))
		buf.WriteString("\n")
	}
	return buf.String()
}

// --- Clipboard Operations ---

// GetClipboard returns the content that the application wrote to the system
// clipboard via OSC 52 (selection 'c').
func (t *Terminal) GetClipboard() string {
	t.mu.RLock()
	defer t.mu.RUnlock()
	return t.buf.clipboard
}

// GetPrimarySelection returns the content that the application wrote to the
// X11 primary selection via OSC 52 (selection 'p' or 's').
func (t *Terminal) GetPrimarySelection() string {
	t.mu.RLock()
	defer t.mu.RUnlock()
	return t.buf.primarySelection
}

// SetClipboardResponse sets the content that will be returned when the
// application requests clipboard content via OSC 52. This simulates the
// terminal providing clipboard content to the application.
func (t *Terminal) SetClipboardResponse(content string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.buf.clipboardResponse = content
}

// SetPrimaryResponse sets the content that will be returned when the
// application requests primary selection content via OSC 52.
func (t *Terminal) SetPrimaryResponse(content string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.buf.primaryResponse = content
}

// OnClipboardRequest sets a callback that is called when the application
// requests clipboard content. This can be used to dynamically provide
// clipboard content.
func (t *Terminal) OnClipboardRequest(fn func(selection string)) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.buf.onClipboardRequest = fn
}

// --- Paste Operations ---

// Paste sends text to the terminal as if it were pasted. If bracketed paste
// mode is enabled by the application, the text will be wrapped in bracketed
// paste sequences (\x1b[200~ ... \x1b[201~).
func (t *Terminal) Paste(text string) error {
	// Always use bracketed paste for safety - modern TUI apps typically
	// enable this mode.
	return t.Write("\x1b[200~" + text + "\x1b[201~")
}

// PasteRaw sends text to the terminal without bracketed paste sequences.
// Use this when testing applications that don't support bracketed paste.
func (t *Terminal) PasteRaw(text string) error {
	return t.Write(text)
}

// SendOSC52Clipboard sends clipboard content via OSC 52, simulating what a
// terminal would send in response to a clipboard read request.
// Selection can be 'c' (clipboard), 'p' (primary), or 's' (selection).
func (t *Terminal) SendOSC52Clipboard(selection, content string) error {
	encoded := base64.StdEncoding.EncodeToString([]byte(content))
	return t.Write(fmt.Sprintf("\x1b]52;%s;%s\x07", selection, encoded))
}

// --- Mouse Operations ---

// MouseClick sends an SGR mouse click event at the specified position.
// Button: 0=left, 1=middle, 2=right
// x, y are 1-based coordinates.
func (t *Terminal) MouseClick(button, x, y int) error {
	// SGR mouse encoding: CSI < button ; x ; y M (press) / m (release)
	// Button encoding: 0=left, 1=middle, 2=right
	press := fmt.Sprintf("\x1b[<%d;%d;%dM", button, x, y)
	release := fmt.Sprintf("\x1b[<%d;%d;%dm", button, x, y)
	if err := t.Write(press); err != nil {
		return err
	}
	return t.Write(release)
}

// MiddleClick sends an SGR middle-click mouse event at the specified position.
// This is typically used to paste from the X11 primary selection.
// x, y are 1-based coordinates.
func (t *Terminal) MiddleClick(x, y int) error {
	return t.MouseClick(1, x, y)
}

// LeftClick sends an SGR left-click mouse event at the specified position.
// x, y are 1-based coordinates.
func (t *Terminal) LeftClick(x, y int) error {
	return t.MouseClick(0, x, y)
}

// RightClick sends an SGR right-click mouse event at the specified position.
// x, y are 1-based coordinates.
func (t *Terminal) RightClick(x, y int) error {
	return t.MouseClick(2, x, y)
}

// MouseDrag sends SGR mouse drag events from (x1, y1) to (x2, y2).
// Button: 0=left, 1=middle, 2=right
// Coordinates are 1-based.
func (t *Terminal) MouseDrag(button, x1, y1, x2, y2 int) error {
	// Press at start position
	press := fmt.Sprintf("\x1b[<%d;%d;%dM", button, x1, y1)
	if err := t.Write(press); err != nil {
		return err
	}

	// Movement events (button + 32 indicates motion)
	motionButton := button + 32
	// Simple linear interpolation for the drag
	dx := 0
	if x2 > x1 {
		dx = 1
	} else if x2 < x1 {
		dx = -1
	}
	dy := 0
	if y2 > y1 {
		dy = 1
	} else if y2 < y1 {
		dy = -1
	}

	x, y := x1, y1
	for x != x2 || y != y2 {
		if x != x2 {
			x += dx
		}
		if y != y2 {
			y += dy
		}
		move := fmt.Sprintf("\x1b[<%d;%d;%dM", motionButton, x, y)
		if err := t.Write(move); err != nil {
			return err
		}
	}

	// Release at end position
	release := fmt.Sprintf("\x1b[<%d;%d;%dm", button, x2, y2)
	return t.Write(release)
}

// LeftDrag sends SGR left mouse drag events from (x1, y1) to (x2, y2).
// This is typically used to select text.
func (t *Terminal) LeftDrag(x1, y1, x2, y2 int) error {
	return t.MouseDrag(0, x1, y1, x2, y2)
}

// Locator finds elements in the terminal.
type Locator struct {
	terminal *Terminal
	text     string
	regex    *regexp.Regexp
	full     bool // If true, search for substring match; if false, require exact line match.
}

// GetByText returns a locator that finds text in the terminal.
func (t *Terminal) GetByText(text string, opts ...LocatorOption) *Locator {
	l := &Locator{terminal: t, text: text}
	for _, opt := range opts {
		opt(l)
	}
	return l
}

// GetByRegex returns a locator that matches a regex pattern.
func (t *Terminal) GetByRegex(pattern *regexp.Regexp, opts ...LocatorOption) *Locator {
	l := &Locator{terminal: t, regex: pattern, full: true}
	for _, opt := range opts {
		opt(l)
	}
	return l
}

// LocatorOption configures a Locator.
type LocatorOption func(*Locator)

// WithFull enables substring matching (equivalent to { full: true } in tui-test).
func WithFull() LocatorOption {
	return func(l *Locator) { l.full = true }
}

// IsVisible returns true if the text is currently visible in the terminal.
func (l *Locator) IsVisible() bool {
	output := l.terminal.Output()
	if l.regex != nil {
		return l.regex.MatchString(output)
	}
	if l.full {
		return strings.Contains(output, l.text)
	}
	// Exact line match.
	for line := range strings.SplitSeq(output, "\n") {
		if strings.TrimSpace(line) == l.text {
			return true
		}
	}
	return false
}

// WaitVisible waits for the text to become visible with a timeout.
func (l *Locator) WaitVisible(timeout time.Duration) error {
	return poll(timeout, 50*time.Millisecond, l.IsVisible)
}

func (l *Locator) String() string {
	if l.regex != nil {
		return l.regex.String()
	}
	return l.text
}

// poll repeatedly calls fn until it returns true or timeout is reached.
func poll(timeout, interval time.Duration, fn func() bool) error {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if fn() {
			return nil
		}
		time.Sleep(interval)
	}
	return fmt.Errorf("timeout after %v", timeout)
}
