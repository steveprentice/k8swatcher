package watch

import (
	"context"
	"testing"

	apiextv1 "k8s.io/apiextensions-apiserver/pkg/apis/apiextensions/v1"
	fakeext "k8s.io/apiextensions-apiserver/pkg/client/clientset/clientset/fake"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

func TestDiscoverCRDResourcesFiltersToNamespacedServedVersions(t *testing.T) {
	namespaced := &apiextv1.CustomResourceDefinition{
		ObjectMeta: metav1.ObjectMeta{Name: "widgets.example.com"},
		Spec: apiextv1.CustomResourceDefinitionSpec{
			Group: "example.com",
			Names: apiextv1.CustomResourceDefinitionNames{
				Plural: "widgets",
				Kind:   "Widget",
			},
			Scope: apiextv1.NamespaceScoped,
			Versions: []apiextv1.CustomResourceDefinitionVersion{
				{Name: "v1", Served: true, Storage: true},
				{Name: "v1beta1", Served: false, Storage: false},
			},
		},
	}

	clusterScoped := &apiextv1.CustomResourceDefinition{
		ObjectMeta: metav1.ObjectMeta{Name: "clusters.example.com"},
		Spec: apiextv1.CustomResourceDefinitionSpec{
			Group: "example.com",
			Names: apiextv1.CustomResourceDefinitionNames{
				Plural: "clusters",
				Kind:   "ClusterThing",
			},
			Scope: apiextv1.ClusterScoped,
			Versions: []apiextv1.CustomResourceDefinitionVersion{
				{Name: "v1", Served: true, Storage: true},
			},
		},
	}

	client := fakeext.NewSimpleClientset(namespaced, clusterScoped)

	defs, err := discoverCRDResources(context.Background(), client)
	if err != nil {
		t.Fatalf("discoverCRDResources returned error: %v", err)
	}
	if len(defs) != 1 {
		t.Fatalf("expected 1 descriptor, got %d", len(defs))
	}
	if defs[0].GVR.Group != "example.com" || defs[0].GVR.Version != "v1" || defs[0].GVR.Resource != "widgets" {
		t.Fatalf("unexpected descriptor: %+v", defs[0])
	}
	if !defs[0].IsCRD {
		t.Fatalf("expected descriptor to be marked as CRD")
	}
}
