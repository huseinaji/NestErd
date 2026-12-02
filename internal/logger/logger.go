package logger

import (
	"fmt"
	"io"
	"os"

	"github.com/nesterd/nester/internal/schema"
)

// Logger provides clean, structured CLI output with optional verbose diagnostics.
type Logger struct {
	Out     io.Writer
	ErrOut  io.Writer
	Verbose bool
}

// New creates a Logger writing to stdout and stderr.
func New(verbose bool) *Logger {
	return &Logger{
		Out:     os.Stdout,
		ErrOut:  os.Stderr,
		Verbose: verbose,
	}
}

func (l *Logger) Banner(version string) {
	fmt.Fprintf(l.Out, "NestERD v%s\n\n", version)
}

func (l *Logger) Success(msg string, args ...any) {
	fmt.Fprintf(l.Out, "✓ %s\n", fmt.Sprintf(msg, args...))
}

func (l *Logger) Info(msg string, args ...any) {
	fmt.Fprintf(l.Out, "  %s\n", fmt.Sprintf(msg, args...))
}

func (l *Logger) Debug(msg string, args ...any) {
	if !l.Verbose {
		return
	}
	fmt.Fprintf(l.Out, "[debug] %s\n", fmt.Sprintf(msg, args...))
}

func (l *Logger) Warn(msg string, args ...any) {
	fmt.Fprintf(l.ErrOut, "⚠ %s\n", fmt.Sprintf(msg, args...))
}

func (l *Logger) Error(msg string, args ...any) {
	fmt.Fprintf(l.ErrOut, "✗ %s\n", fmt.Sprintf(msg, args...))
}

func (l *Logger) PrintWarnings(warnings []schema.Warning) {
	if len(warnings) == 0 {
		return
	}
	fmt.Fprintln(l.Out, "\nWarnings:")
	for _, w := range warnings {
		loc := ""
		if w.File != "" {
			if w.Line > 0 {
				loc = fmt.Sprintf(" (%s:%d)", w.File, w.Line)
			} else {
				loc = fmt.Sprintf(" (%s)", w.File)
			}
		}
		fmt.Fprintf(l.Out, "  - [%s] %s%s\n", w.Code, w.Message, loc)
		if l.Verbose && w.Hint != "" {
			fmt.Fprintf(l.Out, "      hint: %s\n", w.Hint)
		}
	}
}
