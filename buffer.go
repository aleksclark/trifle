package trifle

import (
	"bytes"
	"sync"
)

const (
	maxScrollback = 10000
)

// Buffer provides ANSI-aware terminal buffer emulation.
type Buffer struct {
	mu           sync.RWMutex
	rows         int
	cols         int
	cells        [][]rune
	scrollback   [][]rune
	cursor       position
	savedCursor  position
	scrollTop    int
	scrollBottom int
	parser       *ansiParser

	// Clipboard state captured from OSC 52 sequences.
	clipboard        string // 'c' selection (system clipboard)
	primarySelection string // 'p' selection (X11 primary)

	// Clipboard responses to inject for OSC 52 read requests.
	clipboardResponse string
	primaryResponse   string

	// Callback for when the application requests clipboard content.
	onClipboardRequest func(selection string)
}

type position struct {
	x, y int
}

// NewBuffer creates a new terminal buffer.
func NewBuffer(rows, cols int) *Buffer {
	b := &Buffer{
		rows:         rows,
		cols:         cols,
		scrollTop:    0,
		scrollBottom: rows - 1,
	}
	b.cells = b.makeGrid(rows, cols)
	b.parser = newAnsiParser(b)
	return b
}

// makeGrid creates a 2D rune grid filled with spaces.
func (b *Buffer) makeGrid(rows, cols int) [][]rune {
	grid := make([][]rune, rows)
	for i := range grid {
		grid[i] = b.makeRow(cols)
	}
	return grid
}

// makeRow creates a row filled with spaces.
func (b *Buffer) makeRow(cols int) []rune {
	row := make([]rune, cols)
	for j := range row {
		row[j] = ' '
	}
	return row
}

// Write processes ANSI escape sequences and updates the buffer.
func (b *Buffer) Write(data []byte) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.parser.parse(data)
}

// Resize changes the buffer dimensions.
func (b *Buffer) Resize(rows, cols int) {
	b.mu.Lock()
	defer b.mu.Unlock()

	newCells := b.makeGrid(rows, cols)

	// Copy old content.
	copyRows := min(rows, b.rows)
	copyCols := min(cols, b.cols)
	for i := range copyRows {
		copy(newCells[i][:copyCols], b.cells[i][:copyCols])
	}

	b.cells = newCells
	b.rows = rows
	b.cols = cols
	b.scrollBottom = rows - 1
	b.cursor.x = clamp(b.cursor.x, 0, cols-1)
	b.cursor.y = clamp(b.cursor.y, 0, rows-1)
}

// GetCells returns the buffer content as a 2D string slice.
func (b *Buffer) GetCells() [][]string {
	b.mu.RLock()
	defer b.mu.RUnlock()
	return b.runesToStrings(b.cells)
}

// GetViewableCells returns the visible viewport as a 2D string slice.
func (b *Buffer) GetViewableCells() [][]string {
	return b.GetCells()
}

// runesToStrings converts a 2D rune slice to 2D string slice.
func (b *Buffer) runesToStrings(cells [][]rune) [][]string {
	result := make([][]string, len(cells))
	for i, row := range cells {
		result[i] = make([]string, len(row))
		for j, r := range row {
			result[i][j] = string(r)
		}
	}
	return result
}

// String returns the buffer content as a single string with scrollback.
func (b *Buffer) String() string {
	b.mu.RLock()
	defer b.mu.RUnlock()

	var buf bytes.Buffer
	for _, row := range b.scrollback {
		buf.WriteString(string(row))
		buf.WriteRune('\n')
	}
	for _, row := range b.cells {
		buf.WriteString(string(row))
		buf.WriteRune('\n')
	}
	return buf.String()
}

// putChar writes a character at the current cursor position.
func (b *Buffer) putChar(r rune) {
	if b.cursorInBounds() {
		b.cells[b.cursor.y][b.cursor.x] = r
	}
	b.cursor.x++
	if b.cursor.x >= b.cols {
		b.cursor.x = 0
		b.lineFeed()
	}
}

func (b *Buffer) cursorInBounds() bool {
	return b.cursor.y >= 0 && b.cursor.y < b.rows &&
		b.cursor.x >= 0 && b.cursor.x < b.cols
}

// lineFeed moves cursor down, scrolling if needed.
func (b *Buffer) lineFeed() {
	if b.cursor.y >= b.scrollBottom {
		b.scrollUp()
	} else {
		b.cursor.y++
	}
}

// scrollUp scrolls the scroll region up by one line.
func (b *Buffer) scrollUp() {
	// Save the top line to scrollback.
	if b.scrollTop == 0 {
		scrolledLine := make([]rune, b.cols)
		copy(scrolledLine, b.cells[0])
		b.scrollback = append(b.scrollback, scrolledLine)
		if len(b.scrollback) > maxScrollback {
			b.scrollback = b.scrollback[1:]
		}
	}
	// Move lines up.
	for i := b.scrollTop; i < b.scrollBottom; i++ {
		b.cells[i] = b.cells[i+1]
	}
	b.cells[b.scrollBottom] = b.makeRow(b.cols)
}

// scrollDown scrolls the scroll region down by one line.
func (b *Buffer) scrollDown() {
	for i := b.scrollBottom; i > b.scrollTop; i-- {
		b.cells[i] = b.cells[i-1]
	}
	b.cells[b.scrollTop] = b.makeRow(b.cols)
}

func (b *Buffer) carriageReturn() { b.cursor.x = 0 }

// clearLine clears the current line. Mode: 0=cursor to end, 1=start to cursor, 2=entire.
func (b *Buffer) clearLine(mode int) {
	if b.cursor.y < 0 || b.cursor.y >= b.rows {
		return
	}
	row := b.cells[b.cursor.y]
	start, end := 0, b.cols

	switch mode {
	case 0:
		start = b.cursor.x
	case 1:
		end = min(b.cursor.x+1, b.cols)
	}

	for x := start; x < end; x++ {
		row[x] = ' '
	}
}

// clearScreen clears the screen. Mode: 0=cursor to end, 1=start to cursor, 2/3=entire.
func (b *Buffer) clearScreen(mode int) {
	switch mode {
	case 0:
		b.clearLine(0)
		b.fillRows(b.cursor.y+1, b.rows, ' ')
	case 1:
		b.fillRows(0, b.cursor.y, ' ')
		b.clearLine(1)
	case 2, 3:
		b.fillRows(0, b.rows, ' ')
	}
}

// fillRows fills rows [start, end) with a character.
func (b *Buffer) fillRows(start, end int, r rune) {
	for y := start; y < end; y++ {
		for x := range b.cols {
			b.cells[y][x] = r
		}
	}
}

func (b *Buffer) setCursor(row, col int) {
	b.cursor.y = clamp(row-1, 0, b.rows-1)
	b.cursor.x = clamp(col-1, 0, b.cols-1)
}

func (b *Buffer) moveCursor(dx, dy int) {
	b.cursor.x = clamp(b.cursor.x+dx, 0, b.cols-1)
	b.cursor.y = clamp(b.cursor.y+dy, 0, b.rows-1)
}

func (b *Buffer) saveCursor()    { b.savedCursor = b.cursor }
func (b *Buffer) restoreCursor() { b.cursor = b.savedCursor }

func (b *Buffer) setScrollRegion(top, bottom int) {
	b.scrollTop = clamp(top-1, 0, b.rows-1)
	b.scrollBottom = clamp(bottom-1, 0, b.rows-1)
	if b.scrollTop > b.scrollBottom {
		b.scrollTop, b.scrollBottom = b.scrollBottom, b.scrollTop
	}
}

func (b *Buffer) insertLines(n int) {
	for range n {
		for y := b.scrollBottom; y > b.cursor.y; y-- {
			b.cells[y] = b.cells[y-1]
		}
		b.cells[b.cursor.y] = b.makeRow(b.cols)
	}
}

func (b *Buffer) deleteLines(n int) {
	for range n {
		for y := b.cursor.y; y < b.scrollBottom; y++ {
			b.cells[y] = b.cells[y+1]
		}
		b.cells[b.scrollBottom] = b.makeRow(b.cols)
	}
}

func (b *Buffer) insertChars(n int) {
	if b.cursor.y < 0 || b.cursor.y >= b.rows {
		return
	}
	row := b.cells[b.cursor.y]
	for x := b.cols - 1; x >= b.cursor.x+n; x-- {
		row[x] = row[x-n]
	}
	for x := b.cursor.x; x < b.cursor.x+n && x < b.cols; x++ {
		row[x] = ' '
	}
}

func (b *Buffer) deleteChars(n int) {
	if b.cursor.y < 0 || b.cursor.y >= b.rows {
		return
	}
	row := b.cells[b.cursor.y]
	for x := b.cursor.x; x < b.cols-n; x++ {
		row[x] = row[x+n]
	}
	for x := b.cols - n; x < b.cols; x++ {
		row[x] = ' '
	}
}

func (b *Buffer) eraseChars(n int) {
	if b.cursor.y < 0 || b.cursor.y >= b.rows {
		return
	}
	for x := b.cursor.x; x < b.cursor.x+n && x < b.cols; x++ {
		b.cells[b.cursor.y][x] = ' '
	}
}

func clamp(v, lo, hi int) int {
	return max(lo, min(v, hi))
}

// setClipboard stores clipboard content from OSC 52 write.
func (b *Buffer) setClipboard(selection, content string) {
	switch selection {
	case "c":
		b.clipboard = content
	case "p", "s":
		b.primarySelection = content
	}
}

// getClipboardResponse returns the response for OSC 52 read requests.
func (b *Buffer) getClipboardResponse(selection string) string {
	switch selection {
	case "c":
		return b.clipboardResponse
	case "p", "s":
		return b.primaryResponse
	default:
		return ""
	}
}

// truncateString truncates a string for display in error messages.
func truncateString(s string, maxLen int) string {
	if len(s) <= maxLen {
		return s
	}
	return s[:maxLen] + "..."
}
