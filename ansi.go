package trifle

import (
	"encoding/base64"
	"regexp"
	"strconv"
	"strings"
)

// ansiParser parses ANSI escape sequences.
type ansiParser struct {
	buf   *Buffer
	state parserState
	seq   []byte
}

type parserState int

const (
	stateGround parserState = iota
	stateEscape
	stateCSI
	stateOSC
)

func newAnsiParser(buf *Buffer) *ansiParser {
	return &ansiParser{buf: buf, state: stateGround}
}

var csiRegex = regexp.MustCompile(`^\[([0-9;?]*)([A-Za-z~@])`)

func (p *ansiParser) parse(data []byte) {
	for i := 0; i < len(data); i++ {
		c := data[i]
		switch p.state {
		case stateGround:
			i += p.handleGround(c, data[i:]) - 1

		case stateEscape:
			p.handleEscape(c)

		case stateCSI:
			p.seq = append(p.seq, c)
			if p.isCSITerminator(c) {
				p.handleCSI()
				p.state = stateGround
				p.seq = p.seq[:0]
			}

		case stateOSC:
			if c == '\x07' || c == '\x1b' {
				p.handleOSC()
				p.state = stateGround
				p.seq = p.seq[:0]
				if c == '\x1b' && i+1 < len(data) && data[i+1] == '\\' {
					i++
				}
			} else {
				p.seq = append(p.seq, c)
			}
		}
	}
}

func (p *ansiParser) handleGround(c byte, remaining []byte) int {
	switch c {
	case '\x1b':
		p.state = stateEscape
		p.seq = p.seq[:0]
		return 1
	case '\r':
		p.buf.carriageReturn()
	case '\n', '\x0b', '\x0c':
		p.buf.lineFeed()
	case '\b':
		if p.buf.cursor.x > 0 {
			p.buf.cursor.x--
		}
	case '\t':
		p.buf.cursor.x = ((p.buf.cursor.x / 8) + 1) * 8
		if p.buf.cursor.x >= p.buf.cols {
			p.buf.cursor.x = p.buf.cols - 1
		}
	case '\x07':
		// Bell - ignore.
	default:
		return p.handleChar(c, remaining)
	}
	return 1
}

func (p *ansiParser) handleChar(c byte, remaining []byte) int {
	if c >= 0x20 && c < 0x7f {
		p.buf.putChar(rune(c))
		return 1
	}
	if c >= 0xc0 {
		return p.handleUTF8(c, remaining)
	}
	return 1
}

func (p *ansiParser) handleUTF8(c byte, remaining []byte) int {
	var r rune
	var size int

	switch {
	case c >= 0xf0 && len(remaining) >= 4:
		r = rune(c&0x07)<<18 | rune(remaining[1]&0x3f)<<12 |
			rune(remaining[2]&0x3f)<<6 | rune(remaining[3]&0x3f)
		size = 4
	case c >= 0xe0 && len(remaining) >= 3:
		r = rune(c&0x0f)<<12 | rune(remaining[1]&0x3f)<<6 | rune(remaining[2]&0x3f)
		size = 3
	case c >= 0xc0 && len(remaining) >= 2:
		r = rune(c&0x1f)<<6 | rune(remaining[1]&0x3f)
		size = 2
	default:
		return 1
	}

	p.buf.putChar(r)
	return size
}

func (p *ansiParser) handleEscape(c byte) {
	switch c {
	case '[':
		p.state = stateCSI
		p.seq = append(p.seq, c)
	case ']':
		p.state = stateOSC
		p.seq = append(p.seq, c)
	case '7':
		p.buf.saveCursor()
		p.state = stateGround
	case '8':
		p.buf.restoreCursor()
		p.state = stateGround
	case 'D':
		p.buf.lineFeed()
		p.state = stateGround
	case 'E':
		p.buf.carriageReturn()
		p.buf.lineFeed()
		p.state = stateGround
	case 'M':
		if p.buf.cursor.y > p.buf.scrollTop {
			p.buf.cursor.y--
		} else {
			p.buf.scrollDown()
		}
		p.state = stateGround
	case 'c':
		p.buf.cursor.x = 0
		p.buf.cursor.y = 0
		p.buf.clearScreen(2)
		p.state = stateGround
	default:
		p.state = stateGround
	}
}

// handleOSC handles Operating System Command sequences.
// Supports OSC 52 for clipboard operations.
func (p *ansiParser) handleOSC() {
	// seq starts with ']', skip it
	if len(p.seq) < 2 {
		return
	}

	seqStr := string(p.seq[1:]) // Skip the leading ']'

	// Parse OSC 52: clipboard operations
	// Format: 52;selection;data
	if strings.HasPrefix(seqStr, "52;") {
		parts := strings.SplitN(seqStr, ";", 3)
		if len(parts) < 3 {
			return
		}
		selection := parts[1] // c=clipboard, p=primary, s=selection
		data := parts[2]

		if data == "?" {
			// This is a read request - application wants clipboard content.
			// Trigger callback if set, and send response.
			if p.buf.onClipboardRequest != nil {
				p.buf.onClipboardRequest(selection)
			}
		} else {
			// This is a write - application is setting clipboard content.
			decoded, err := base64.StdEncoding.DecodeString(data)
			if err == nil {
				p.buf.setClipboard(selection, string(decoded))
			}
		}
	}
}

func (p *ansiParser) isCSITerminator(c byte) bool {
	return (c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z') || c == '~' || c == '@'
}

func (p *ansiParser) handleCSI() {
	matches := csiRegex.FindSubmatch(p.seq)
	if matches == nil {
		return
	}

	params := parseCSIParams(string(matches[1]))
	cmd := matches[2][0]

	switch cmd {
	case 'A':
		p.buf.moveCursor(0, -getParam(params, 0, 1))
	case 'B':
		p.buf.moveCursor(0, getParam(params, 0, 1))
	case 'C':
		p.buf.moveCursor(getParam(params, 0, 1), 0)
	case 'D':
		p.buf.moveCursor(-getParam(params, 0, 1), 0)
	case 'E':
		p.buf.moveCursor(0, getParam(params, 0, 1))
		p.buf.cursor.x = 0
	case 'F':
		p.buf.moveCursor(0, -getParam(params, 0, 1))
		p.buf.cursor.x = 0
	case 'G':
		p.buf.cursor.x = clamp(getParam(params, 0, 1)-1, 0, p.buf.cols-1)
	case 'H', 'f':
		p.buf.setCursor(getParam(params, 0, 1), getParam(params, 1, 1))
	case 'J':
		p.buf.clearScreen(getParam(params, 0, 0))
	case 'K':
		p.buf.clearLine(getParam(params, 0, 0))
	case 'L':
		p.buf.insertLines(getParam(params, 0, 1))
	case 'M':
		p.buf.deleteLines(getParam(params, 0, 1))
	case 'P':
		p.buf.deleteChars(getParam(params, 0, 1))
	case 'X':
		p.buf.eraseChars(getParam(params, 0, 1))
	case '@':
		p.buf.insertChars(getParam(params, 0, 1))
	case 'd':
		p.buf.cursor.y = clamp(getParam(params, 0, 1)-1, 0, p.buf.rows-1)
	case 'r':
		p.buf.setScrollRegion(getParam(params, 0, 1), getParam(params, 1, p.buf.rows))
	case 's':
		p.buf.saveCursor()
	case 'u':
		p.buf.restoreCursor()
		// Ignore: m (SGR), h/l (mode), n (DSR), t (window), c (DA).
	}
}

func parseCSIParams(s string) []int {
	if s == "" || s == "?" {
		return nil
	}
	s = strings.TrimPrefix(s, "?")
	parts := strings.Split(s, ";")
	params := make([]int, len(parts))
	for i, part := range parts {
		params[i], _ = strconv.Atoi(part)
	}
	return params
}

func getParam(params []int, idx, defaultVal int) int {
	if idx < len(params) && params[idx] != 0 {
		return params[idx]
	}
	return defaultVal
}
