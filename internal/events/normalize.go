package events

import (
	"fmt"
	"sort"
	"strings"
	"time"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"

	"k8swatcher/internal/model"
)

func ErrorEvent(mode string, err error) model.Event {
	msg := "unknown error"
	if err != nil {
		msg = err.Error()
	}
	return model.Event{
		Timestamp: time.Now(),
		Mode:      mode,
		Action:    model.ActionError,
		Summary:   "watch error",
		Error:     msg,
	}
}

func StartEvent(mode, summary string) model.Event {
	return model.Event{
		Timestamp: time.Now(),
		Mode:      mode,
		Action:    model.ActionStart,
		Summary:   summary,
	}
}

func BuildEvent(mode, action string, desc ResourceDescriptor, oldObj, newObj *unstructured.Unstructured) (model.Event, bool) {
	now := time.Now()

	ref := buildRef(desc, chooseObj(oldObj, newObj))
	event := model.Event{
		Timestamp: now,
		Mode:      mode,
		Action:    action,
		Resource:  ref,
	}

	if mode == model.ModeRaw {
		event.Summary = rawSummary(action)
		event.Raw = &model.RawMeta{}
		if oldObj != nil {
			event.Raw.OldResourceVersion = oldObj.GetResourceVersion()
		}
		if newObj != nil {
			event.Raw.ResourceVersion = newObj.GetResourceVersion()
		}
		return event, true
	}

	switch action {
	case model.ActionAdded:
		event.Summary = curatedSummary(action, nil)
		return event, true
	case model.ActionDeleted:
		event.Summary = curatedSummary(action, nil)
		return event, true
	case model.ActionBookmark:
		event.Summary = "bookmark"
		return event, true
	case model.ActionUpdated:
		changes := curatedChanges(desc, oldObj, newObj)
		if len(changes) == 0 {
			return model.Event{}, false
		}
		event.Changes = changes
		event.Summary = curatedSummary(action, changes)
		return event, true
	default:
		event.Summary = strings.ToLower(action)
		return event, true
	}
}

func buildRef(desc ResourceDescriptor, obj *unstructured.Unstructured) model.ResourceRef {
	ref := model.ResourceRef{
		Group:    desc.GVR.Group,
		Version:  desc.GVR.Version,
		Resource: desc.GVR.Resource,
		Kind:     desc.Kind,
	}
	if obj == nil {
		return ref
	}
	ref.Namespace = obj.GetNamespace()
	ref.Name = obj.GetName()
	ref.UID = string(obj.GetUID())
	if kind := obj.GetKind(); kind != "" {
		ref.Kind = kind
	}
	return ref
}

func chooseObj(oldObj, newObj *unstructured.Unstructured) *unstructured.Unstructured {
	if newObj != nil {
		return newObj
	}
	return oldObj
}

func rawSummary(action string) string {
	switch action {
	case model.ActionAdded:
		return "object added"
	case model.ActionDeleted:
		return "object deleted"
	case model.ActionUpdated:
		return "object updated"
	default:
		return strings.ToLower(action)
	}
}

func curatedSummary(action string, changes []model.Change) string {
	switch action {
	case model.ActionAdded:
		return "created"
	case model.ActionDeleted:
		return "deleted"
	case model.ActionUpdated:
		if len(changes) == 0 {
			return "updated"
		}
		max := 2
		if len(changes) < max {
			max = len(changes)
		}
		parts := make([]string, 0, max)
		for _, c := range changes[:max] {
			if c.Before != "" && c.After != "" {
				parts = append(parts, fmt.Sprintf("%s %s->%s", c.Path, c.Before, c.After))
				continue
			}
			if c.After != "" {
				parts = append(parts, fmt.Sprintf("%s=%s", c.Path, c.After))
				continue
			}
			parts = append(parts, c.Path)
		}
		if len(changes) > max {
			return "updated: " + strings.Join(parts, ", ") + fmt.Sprintf(" (+%d)", len(changes)-max)
		}
		return "updated: " + strings.Join(parts, ", ")
	default:
		return strings.ToLower(action)
	}
}

func curatedChanges(desc ResourceDescriptor, oldObj, newObj *unstructured.Unstructured) []model.Change {
	if oldObj == nil || newObj == nil {
		return nil
	}

	changes := make([]model.Change, 0, 8)

	addIntChange(&changes, "metadata.generation", oldObj.Object, newObj.Object, "metadata", "generation")
	addIntChange(&changes, "status.observedGeneration", oldObj.Object, newObj.Object, "status", "observedGeneration")
	addStringChange(&changes, "status.phase", oldObj.Object, newObj.Object, "status", "phase")
	addStringChange(&changes, "status.state", oldObj.Object, newObj.Object, "status", "state")
	addIntChange(&changes, "spec.replicas", oldObj.Object, newObj.Object, "spec", "replicas")
	addIntChange(&changes, "status.replicas", oldObj.Object, newObj.Object, "status", "replicas")
	addIntChange(&changes, "status.updatedReplicas", oldObj.Object, newObj.Object, "status", "updatedReplicas")
	addIntChange(&changes, "status.readyReplicas", oldObj.Object, newObj.Object, "status", "readyReplicas")
	addIntChange(&changes, "status.availableReplicas", oldObj.Object, newObj.Object, "status", "availableReplicas")
	addIntChange(&changes, "status.unavailableReplicas", oldObj.Object, newObj.Object, "status", "unavailableReplicas")
	addIntChange(&changes, "status.succeeded", oldObj.Object, newObj.Object, "status", "succeeded")
	addIntChange(&changes, "status.failed", oldObj.Object, newObj.Object, "status", "failed")

	oldConds := conditionDigest(oldObj.Object)
	newConds := conditionDigest(newObj.Object)
	if oldConds != newConds {
		changes = append(changes, model.Change{Path: "status.conditions", Before: oldConds, After: newConds})
	}

	oldContainerDigest := containerStatusDigest(oldObj.Object)
	newContainerDigest := containerStatusDigest(newObj.Object)
	if oldContainerDigest != newContainerDigest {
		changes = append(changes, model.Change{Path: "status.containerStatuses", Before: oldContainerDigest, After: newContainerDigest})
	}

	if desc.GVR.Resource == "events" {
		eventSpecific := eventSpecificChanges(oldObj.Object, newObj.Object)
		if len(eventSpecific) == 0 {
			return nil
		}
		return eventSpecific
	}

	return normalizeChanges(changes)
}

func eventSpecificChanges(oldObj, newObj map[string]interface{}) []model.Change {
	changes := make([]model.Change, 0, 3)
	addStringChange(&changes, "reason", oldObj, newObj, "reason")
	addStringChange(&changes, "type", oldObj, newObj, "type")
	addStringChange(&changes, "message", oldObj, newObj, "message")
	addStringChange(&changes, "note", oldObj, newObj, "note")
	return normalizeChanges(changes)
}

func addStringChange(changes *[]model.Change, path string, oldObj, newObj map[string]interface{}, fields ...string) {
	before, _, _ := unstructured.NestedString(oldObj, fields...)
	after, _, _ := unstructured.NestedString(newObj, fields...)
	if before == after {
		return
	}
	*changes = append(*changes, model.Change{Path: path, Before: before, After: after})
}

func addIntChange(changes *[]model.Change, path string, oldObj, newObj map[string]interface{}, fields ...string) {
	before, okBefore, _ := unstructured.NestedInt64(oldObj, fields...)
	after, okAfter, _ := unstructured.NestedInt64(newObj, fields...)
	if !okBefore && !okAfter {
		return
	}
	if before == after {
		return
	}
	*changes = append(*changes, model.Change{Path: path, Before: fmt.Sprintf("%d", before), After: fmt.Sprintf("%d", after)})
}

func conditionDigest(obj map[string]interface{}) string {
	conds, found, _ := unstructured.NestedSlice(obj, "status", "conditions")
	if !found || len(conds) == 0 {
		return ""
	}

	typed := make([]metav1.Condition, 0, len(conds))
	for _, entry := range conds {
		m, ok := entry.(map[string]interface{})
		if !ok {
			continue
		}
		c := metav1.Condition{}
		if v, ok := m["type"].(string); ok {
			c.Type = v
		}
		if v, ok := m["status"].(string); ok {
			c.Status = metav1.ConditionStatus(v)
		}
		if v, ok := m["reason"].(string); ok {
			c.Reason = v
		}
		if v, ok := m["message"].(string); ok {
			c.Message = strings.TrimSpace(v)
		}
		if v, ok := m["observedGeneration"].(int64); ok {
			c.ObservedGeneration = v
		}
		typed = append(typed, c)
	}

	sort.SliceStable(typed, func(i, j int) bool {
		return typed[i].Type < typed[j].Type
	})

	parts := make([]string, 0, len(typed))
	for _, c := range typed {
		if c.Type == "" {
			continue
		}
		part := fmt.Sprintf("%s=%s", c.Type, c.Status)
		if c.Reason != "" {
			part += ":" + c.Reason
		}
		if c.Message != "" {
			part += ":" + squeezeWhitespace(c.Message)
		}
		parts = append(parts, part)
	}
	return strings.Join(parts, ";")
}

func containerStatusDigest(obj map[string]interface{}) string {
	statuses, found, _ := unstructured.NestedSlice(obj, "status", "containerStatuses")
	if !found || len(statuses) == 0 {
		return ""
	}

	parts := make([]string, 0, len(statuses))
	for _, entry := range statuses {
		m, ok := entry.(map[string]interface{})
		if !ok {
			continue
		}
		name, _, _ := unstructured.NestedString(m, "name")
		ready, _, _ := unstructured.NestedBool(m, "ready")
		restartCount, _, _ := unstructured.NestedInt64(m, "restartCount")
		state := summarizeContainerState(m)
		if name == "" {
			continue
		}
		parts = append(parts, fmt.Sprintf("%s(ready=%t,restarts=%d,state=%s)", name, ready, restartCount, state))
	}
	sort.Strings(parts)
	return strings.Join(parts, ",")
}

func summarizeContainerState(status map[string]interface{}) string {
	state, ok, _ := unstructured.NestedMap(status, "state")
	if !ok {
		return ""
	}
	for _, key := range []string{"running", "waiting", "terminated"} {
		segment, ok := state[key].(map[string]interface{})
		if !ok {
			continue
		}
		reason, _, _ := unstructured.NestedString(segment, "reason")
		if reason == "" {
			return key
		}
		return key + ":" + reason
	}
	return ""
}

func normalizeChanges(changes []model.Change) []model.Change {
	out := make([]model.Change, 0, len(changes))
	for _, c := range changes {
		if strings.TrimSpace(c.Path) == "" {
			continue
		}
		if c.Before == c.After {
			continue
		}
		if c.Path == "status.conditions" && c.Before == "" && c.After == "" {
			continue
		}
		if c.Path == "status.containerStatuses" && c.Before == "" && c.After == "" {
			continue
		}
		out = append(out, c)
	}
	return out
}

func squeezeWhitespace(s string) string {
	return strings.Join(strings.Fields(s), " ")
}
