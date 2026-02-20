package watch

import (
	"fmt"

	"k8s.io/client-go/discovery"

	"k8swatcher/internal/events"
)

var coreResourceDescriptors = []events.ResourceDescriptor{
	{Kind: "Deployment", Namespaced: true, GVR: gvr("apps", "v1", "deployments")},
	{Kind: "StatefulSet", Namespaced: true, GVR: gvr("apps", "v1", "statefulsets")},
	{Kind: "DaemonSet", Namespaced: true, GVR: gvr("apps", "v1", "daemonsets")},
	{Kind: "ReplicaSet", Namespaced: true, GVR: gvr("apps", "v1", "replicasets")},
	{Kind: "Job", Namespaced: true, GVR: gvr("batch", "v1", "jobs")},
	{Kind: "CronJob", Namespaced: true, GVR: gvr("batch", "v1", "cronjobs")},
	{Kind: "Pod", Namespaced: true, GVR: gvr("", "v1", "pods")},
}

func discoverCoreResources(disco discovery.DiscoveryInterface) ([]events.ResourceDescriptor, error) {
	defs := make([]events.ResourceDescriptor, 0, len(coreResourceDescriptors)+1)
	for _, def := range coreResourceDescriptors {
		if hasResource(disco, def.GVR.GroupVersion().String(), def.GVR.Resource) {
			defs = append(defs, def)
		}
	}

	eventsV1 := events.ResourceDescriptor{Kind: "Event", Namespaced: true, GVR: gvr("events.k8s.io", "v1", "events")}
	if hasResource(disco, eventsV1.GVR.GroupVersion().String(), eventsV1.GVR.Resource) {
		defs = append(defs, eventsV1)
		return defs, nil
	}

	coreEvents := events.ResourceDescriptor{Kind: "Event", Namespaced: true, GVR: gvr("", "v1", "events")}
	if hasResource(disco, coreEvents.GVR.GroupVersion().String(), coreEvents.GVR.Resource) {
		defs = append(defs, coreEvents)
		return defs, nil
	}

	return defs, fmt.Errorf("events resource not found in events.k8s.io/v1 or core/v1")
}

func hasResource(disco discovery.DiscoveryInterface, gv, resource string) bool {
	list, err := disco.ServerResourcesForGroupVersion(gv)
	if err != nil {
		return false
	}
	for _, r := range list.APIResources {
		if r.Name == resource {
			return true
		}
	}
	return false
}
