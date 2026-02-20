package render

import (
	"bytes"
	"encoding/json"
	"testing"
	"time"

	"k8swatcher/internal/model"
)

func TestJSONRendererEncodesEvent(t *testing.T) {
	var b bytes.Buffer
	r := NewJSONRenderer(&b)

	ev := model.Event{
		Timestamp: time.Unix(1, 0).UTC(),
		Mode:      model.ModeCurated,
		Action:    model.ActionAdded,
		Resource: model.ResourceRef{
			Kind:      "Pod",
			Namespace: "infra",
			Name:      "agent-1",
		},
		Summary: "created",
	}

	r.Render(ev)

	var decoded map[string]interface{}
	if err := json.Unmarshal(b.Bytes(), &decoded); err != nil {
		t.Fatalf("failed to decode rendered JSON: %v", err)
	}
	if decoded["mode"] != model.ModeCurated {
		t.Fatalf("expected mode %q, got %v", model.ModeCurated, decoded["mode"])
	}
	if decoded["action"] != model.ActionAdded {
		t.Fatalf("expected action %q, got %v", model.ActionAdded, decoded["action"])
	}
	resource, ok := decoded["resource"].(map[string]interface{})
	if !ok {
		t.Fatalf("expected resource object in JSON")
	}
	if resource["namespace"] != "infra" || resource["name"] != "agent-1" {
		t.Fatalf("unexpected resource payload: %v", resource)
	}
}
