package render

import (
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"golang.org/x/term"

	"k8swatcher/internal/model"
)

const (
	ansiReset   = "\033[0m"
	ansiBold    = "\033[1m"
	ansiFaint   = "\033[2m"
	ansiGray    = "\033[38;5;245m"
	ansiBlue    = "\033[38;5;75m"
	ansiGreen   = "\033[38;5;82m"
	ansiRed     = "\033[38;5;203m"
	ansiYellow  = "\033[38;5;220m"
	ansiMagenta = "\033[38;5;213m"
	ansiCyan    = "\033[38;5;87m"
)

type PrettyRenderer struct {
	out   io.Writer
	color bool
	tsFmt string
}

func NewPrettyRenderer(out io.Writer, opts Options) *PrettyRenderer {
	color := opts.Color && supportsColor(out)
	tsFmt := opts.TimestampFormat
	if tsFmt == "" {
		tsFmt = "time"
	}

	return &PrettyRenderer{
		out:   out,
		color: color,
		tsFmt: tsFmt,
	}
}

func (r *PrettyRenderer) Render(event model.Event) {
	ts := r.formatTS(event.Timestamp)
	action := r.paintAction(event.Action)
	resource := formatResource(event.Resource)

	line := fmt.Sprintf("%s %s", r.paint(ansiGray, ts), action)
	if resource != "" {
		line += " " + r.paint(ansiBlue, resource)
	}
	if event.Summary != "" {
		line += " " + event.Summary
	}
	if event.Error != "" {
		line += " " + r.paint(ansiRed, "error="+event.Error)
	}

	fmt.Fprintln(r.out, line)

	for _, c := range event.Changes {
		rendered := c.Path
		switch {
		case c.Before != "" && c.After != "":
			rendered += fmt.Sprintf(": %s -> %s", c.Before, c.After)
		case c.After != "":
			rendered += fmt.Sprintf(": %s", c.After)
		case c.Before != "":
			rendered += fmt.Sprintf(": %s", c.Before)
		}
		fmt.Fprintln(r.out, "  "+r.paint(ansiFaint, rendered))
	}
}

func (r *PrettyRenderer) formatTS(ts time.Time) string {
	if r.tsFmt == "rfc3339" {
		return ts.Format(time.RFC3339Nano)
	}
	return ts.Format("15:04:05.000")
}

func (r *PrettyRenderer) paintAction(action string) string {
	style := ansiBold
	switch action {
	case model.ActionAdded:
		style += ansiGreen
	case model.ActionUpdated:
		style += ansiCyan
	case model.ActionDeleted:
		style += ansiRed
	case model.ActionError:
		style += ansiRed
	case model.ActionStart:
		style += ansiMagenta
	case model.ActionBookmark:
		style += ansiYellow
	default:
		style += ansiGray
	}
	return r.paint(style, action)
}

func (r *PrettyRenderer) paint(style, text string) string {
	if !r.color || text == "" {
		return text
	}
	return style + text + ansiReset
}

func formatResource(res model.ResourceRef) string {
	if res.Kind == "" && res.Name == "" && res.Resource == "" {
		return ""
	}

	kind := res.Kind
	if kind == "" {
		kind = res.Resource
	}
	id := res.Name
	if res.Namespace != "" {
		id = res.Namespace + "/" + id
	}
	if id == "" {
		return kind
	}
	return strings.TrimSpace(kind + " " + id)
}

func supportsColor(out io.Writer) bool {
	if os.Getenv("NO_COLOR") != "" {
		return false
	}

	f, ok := out.(*os.File)
	if !ok {
		return false
	}
	return term.IsTerminal(int(f.Fd()))
}
