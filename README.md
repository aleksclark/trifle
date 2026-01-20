# Trifle

A lightweight Go library for testing terminal user interfaces (TUIs).

Trifle provides an easy way to spawn and interact with terminal applications in tests, making it possible to write automated tests for Bubble Tea applications and other TUI programs.

## Features

- Spawn terminal applications with custom environment and dimensions
- Send keyboard input and control sequences
- Search for text patterns in terminal output
- Wait for UI changes with timeout support
- Cross-platform support (Linux, macOS, Windows)

## Installation

```bash
go get github.com/aleksclark/trifle
```

## Usage

```go
package main_test

import (
    "testing"
    "time"
    
    "github.com/aleksclark/trifle"
)

func TestMyApp(t *testing.T) {
    term, err := trifle.NewTerminal("./myapp", []string{}, trifle.TerminalOptions{
        Rows: 24,
        Cols: 80,
    })
    if err != nil {
        t.Fatalf("Failed to create terminal: %v", err)
    }
    defer term.Close()
    
    // Wait for text to appear
    locator := term.GetByText("Welcome", trifle.WithFull())
    if err := locator.WaitVisible(5 * time.Second); err != nil {
        t.Errorf("Expected welcome text: %v", err)
    }
    
    // Send input
    if err := term.Write("hello\n"); err != nil {
        t.Fatalf("Failed to write: %v", err)
    }
}
```

## License

MIT
