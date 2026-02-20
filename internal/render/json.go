package render

import (
	"encoding/json"
	"io"

	"k8swatcher/internal/model"
)

type JSONRenderer struct {
	encoder *json.Encoder
}

func NewJSONRenderer(out io.Writer) *JSONRenderer {
	enc := json.NewEncoder(out)
	enc.SetEscapeHTML(false)
	return &JSONRenderer{encoder: enc}
}

func (r *JSONRenderer) Render(event model.Event) {
	_ = r.encoder.Encode(event)
}
