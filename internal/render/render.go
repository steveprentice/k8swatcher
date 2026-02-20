package render

import (
	"io"

	"k8swatcher/internal/model"
)

type Renderer interface {
	Render(model.Event)
}

type Options struct {
	Color           bool
	TimestampFormat string
}

func New(format string, out io.Writer, opts Options) Renderer {
	switch format {
	case model.FormatJSON:
		return NewJSONRenderer(out)
	default:
		return NewPrettyRenderer(out, opts)
	}
}
