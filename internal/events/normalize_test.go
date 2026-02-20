package events

import (
	"testing"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"

	"k8swatcher/internal/model"
)

func TestBuildEventCuratedDeploymentUpdateIncludesMeaningfulChanges(t *testing.T) {
	desc := ResourceDescriptor{
		Kind:       "Deployment",
		Namespaced: true,
		GVR: schema.GroupVersionResource{
			Group:    "apps",
			Version:  "v1",
			Resource: "deployments",
		},
	}

	oldObj := &unstructured.Unstructured{Object: map[string]interface{}{
		"apiVersion": "apps/v1",
		"kind":       "Deployment",
		"metadata": map[string]interface{}{
			"name":            "agent-runner",
			"namespace":       "infra",
			"uid":             "uid-1",
			"resourceVersion": "100",
			"generation":      int64(1),
		},
		"spec": map[string]interface{}{
			"replicas": int64(1),
		},
		"status": map[string]interface{}{
			"readyReplicas": int64(1),
		},
	}}

	newObj := oldObj.DeepCopy()
	_ = unstructured.SetNestedField(newObj.Object, int64(2), "metadata", "generation")
	_ = unstructured.SetNestedField(newObj.Object, int64(2), "spec", "replicas")
	newObj.SetResourceVersion("101")

	ev, ok := BuildEvent(model.ModeCurated, model.ActionUpdated, desc, oldObj, newObj)
	if !ok {
		t.Fatalf("expected curated deployment update to emit event")
	}
	if ev.Action != model.ActionUpdated {
		t.Fatalf("unexpected action: %s", ev.Action)
	}
	if len(ev.Changes) == 0 {
		t.Fatalf("expected non-empty changes")
	}

	foundGeneration := false
	foundReplicas := false
	for _, c := range ev.Changes {
		if c.Path == "metadata.generation" {
			foundGeneration = true
		}
		if c.Path == "spec.replicas" {
			foundReplicas = true
		}
	}
	if !foundGeneration || !foundReplicas {
		t.Fatalf("expected generation and replicas changes, got: %+v", ev.Changes)
	}
}

func TestBuildEventCuratedEventCountOnlyUpdateIsSuppressed(t *testing.T) {
	desc := ResourceDescriptor{
		Kind:       "Event",
		Namespaced: true,
		GVR: schema.GroupVersionResource{
			Group:    "events.k8s.io",
			Version:  "v1",
			Resource: "events",
		},
	}

	oldObj := &unstructured.Unstructured{Object: map[string]interface{}{
		"apiVersion": "events.k8s.io/v1",
		"kind":       "Event",
		"metadata": map[string]interface{}{
			"name":            "pod.1",
			"namespace":       "infra",
			"resourceVersion": "200",
		},
		"reason": "Scheduled",
		"type":   "Normal",
		"note":   "Assigned",
		"series": map[string]interface{}{
			"count": int64(1),
		},
	}}
	newObj := oldObj.DeepCopy()
	_ = unstructured.SetNestedField(newObj.Object, int64(2), "series", "count")
	newObj.SetResourceVersion("201")

	_, ok := BuildEvent(model.ModeCurated, model.ActionUpdated, desc, oldObj, newObj)
	if ok {
		t.Fatalf("expected count-only event update to be suppressed")
	}
}

func TestBuildEventCuratedEventMessageChangeIsEmitted(t *testing.T) {
	desc := ResourceDescriptor{
		Kind:       "Event",
		Namespaced: true,
		GVR: schema.GroupVersionResource{
			Group:    "events.k8s.io",
			Version:  "v1",
			Resource: "events",
		},
	}

	oldObj := &unstructured.Unstructured{Object: map[string]interface{}{
		"apiVersion": "events.k8s.io/v1",
		"kind":       "Event",
		"metadata": map[string]interface{}{
			"name":            "pod.1",
			"namespace":       "infra",
			"resourceVersion": "200",
		},
		"reason": "Scheduled",
		"type":   "Normal",
		"note":   "Assigned",
	}}
	newObj := oldObj.DeepCopy()
	_ = unstructured.SetNestedField(newObj.Object, "Assigned to node-2", "note")
	newObj.SetResourceVersion("201")

	ev, ok := BuildEvent(model.ModeCurated, model.ActionUpdated, desc, oldObj, newObj)
	if !ok {
		t.Fatalf("expected meaningful event update to emit")
	}
	if len(ev.Changes) == 0 {
		t.Fatalf("expected change details for event update")
	}
}
