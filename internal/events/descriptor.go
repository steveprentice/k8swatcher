package events

import "k8s.io/apimachinery/pkg/runtime/schema"

type ResourceDescriptor struct {
	GVR        schema.GroupVersionResource
	Kind       string
	Namespaced bool
	IsCRD      bool
}

func (d ResourceDescriptor) Key(namespace string) string {
	if namespace == "" {
		return d.GVR.String()
	}
	return d.GVR.String() + "/" + namespace
}
