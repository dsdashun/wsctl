package diag

import (
	"encoding/json"
	"fmt"
	"io"
)

type Severity string

const (
	SeverityError Severity = "ERROR"
	SeverityWarn  Severity = "WARN"
)

type Diagnostic struct {
	Severity Severity `json:"severity"`
	Code     string   `json:"code"`
	File     string   `json:"file"`
	Line     int      `json:"line"`
	Col      int      `json:"col"`
	Message  string   `json:"message"`
}

func (d Diagnostic) FormatLocation() string {
	if d.File == "" {
		return ""
	}
	if d.Line > 0 && d.Col > 0 {
		return fmt.Sprintf("%s:%d:%d", d.File, d.Line, d.Col)
	}
	if d.Line > 0 {
		return fmt.Sprintf("%s:%d", d.File, d.Line)
	}
	return d.File
}

func (d Diagnostic) String() string {
	sev := string(d.Severity)
	if d.Severity == SeverityWarn {
		sev = "WARN "
	}
	loc := d.FormatLocation()
	if loc != "" {
		return fmt.Sprintf("%s %s [%s] %s", sev, loc, d.Code, d.Message)
	}
	return fmt.Sprintf("%s [%s] %s", sev, d.Code, d.Message)
}

type JSONReport struct {
	SchemaVersion int          `json:"schema_version"`
	Root          string       `json:"root"`
	Summary       any          `json:"summary"`
	Diagnostics   []Diagnostic `json:"diagnostics"`
}

type Collector struct {
	items []Diagnostic
}

func NewCollector() *Collector {
	return &Collector{}
}

func (c *Collector) add(sev Severity, code, file string, line, col int, msg string) {
	c.items = append(c.items, Diagnostic{
		Severity: sev,
		Code:     code,
		File:     file,
		Line:     line,
		Col:      col,
		Message:  msg,
	})
}

func (c *Collector) Error(code, file string, line, col int, msg string) {
	c.add(SeverityError, code, file, line, col, msg)
}

func (c *Collector) Errorf(code, file string, line, col int, format string, args ...any) {
	c.add(SeverityError, code, file, line, col, fmt.Sprintf(format, args...))
}

func (c *Collector) Warn(code, file string, line, col int, msg string) {
	c.add(SeverityWarn, code, file, line, col, msg)
}

func (c *Collector) Warnf(code, file string, line, col int, format string, args ...any) {
	c.add(SeverityWarn, code, file, line, col, fmt.Sprintf(format, args...))
}

func (c *Collector) HasErrors() bool {
	for _, it := range c.items {
		if it.Severity == SeverityError {
			return true
		}
	}
	return false
}

func (c *Collector) HasWarnings() bool {
	for _, it := range c.items {
		if it.Severity == SeverityWarn {
			return true
		}
	}
	return false
}

func (c *Collector) Errors() []Diagnostic {
	var out []Diagnostic
	for _, it := range c.items {
		if it.Severity == SeverityError {
			out = append(out, it)
		}
	}
	return out
}

func (c *Collector) Warnings() []Diagnostic {
	var out []Diagnostic
	for _, it := range c.items {
		if it.Severity == SeverityWarn {
			out = append(out, it)
		}
	}
	return out
}

func (c *Collector) All() []Diagnostic {
	out := make([]Diagnostic, len(c.items))
	copy(out, c.items)
	return out
}

func (c *Collector) FormatText(w io.Writer) error {
	for _, it := range c.items {
		if _, err := fmt.Fprintln(w, it.String()); err != nil {
			return err
		}
	}
	return nil
}

func (c *Collector) FormatJSON(w io.Writer, schemaVersion int, root string, summary any) error {
	diags := c.All()
	if diags == nil {
		diags = []Diagnostic{}
	}
	report := JSONReport{
		SchemaVersion: schemaVersion,
		Root:          root,
		Summary:       summary,
		Diagnostics:   diags,
	}
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	enc.SetEscapeHTML(false)
	return enc.Encode(report)
}
