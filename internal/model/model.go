package model

import "time"

const (
	ModeCurated = "curated"
	ModeRaw     = "raw"
)

const (
	FormatPretty = "pretty"
	FormatJSON   = "json"
)

const (
	ActionAdded    = "ADDED"
	ActionUpdated  = "UPDATED"
	ActionDeleted  = "DELETED"
	ActionError    = "ERROR"
	ActionStart    = "START"
	ActionBookmark = "BOOKMARK"
)

type ResourceRef struct {
	Group     string `json:"group,omitempty"`
	Version   string `json:"version,omitempty"`
	Resource  string `json:"resource,omitempty"`
	Kind      string `json:"kind,omitempty"`
	Namespace string `json:"namespace,omitempty"`
	Name      string `json:"name,omitempty"`
	UID       string `json:"uid,omitempty"`
}

type Change struct {
	Path   string `json:"path"`
	Before string `json:"before,omitempty"`
	After  string `json:"after,omitempty"`
}

type RawMeta struct {
	ResourceVersion    string `json:"resource_version,omitempty"`
	OldResourceVersion string `json:"old_resource_version,omitempty"`
}

type Event struct {
	Timestamp time.Time   `json:"ts"`
	Mode      string      `json:"mode"`
	Action    string      `json:"action"`
	Resource  ResourceRef `json:"resource,omitempty"`
	Summary   string      `json:"summary,omitempty"`
	Changes   []Change    `json:"changes,omitempty"`
	Raw       *RawMeta    `json:"raw,omitempty"`
	Error     string      `json:"error,omitempty"`
}
