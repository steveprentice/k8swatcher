package watch

import (
	"context"
	"sort"

	apiextv1 "k8s.io/apiextensions-apiserver/pkg/apis/apiextensions/v1"
	apiextclient "k8s.io/apiextensions-apiserver/pkg/client/clientset/clientset"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"k8swatcher/internal/events"
)

func discoverCRDResources(ctx context.Context, client apiextclient.Interface) ([]events.ResourceDescriptor, error) {
	crdList, err := client.ApiextensionsV1().CustomResourceDefinitions().List(ctx, metav1.ListOptions{})
	if err != nil {
		return nil, err
	}

	defs := make([]events.ResourceDescriptor, 0)
	seen := map[string]struct{}{}
	for _, crd := range crdList.Items {
		if crd.Spec.Scope != apiextv1.NamespaceScoped {
			continue
		}
		for _, version := range crd.Spec.Versions {
			if !version.Served {
				continue
			}
			desc := events.ResourceDescriptor{
				Kind:       crd.Spec.Names.Kind,
				Namespaced: true,
				IsCRD:      true,
				GVR:        gvr(crd.Spec.Group, version.Name, crd.Spec.Names.Plural),
			}
			key := desc.GVR.String()
			if _, ok := seen[key]; ok {
				continue
			}
			seen[key] = struct{}{}
			defs = append(defs, desc)
		}
	}

	sort.Slice(defs, func(i, j int) bool {
		return defs[i].GVR.String() < defs[j].GVR.String()
	})
	return defs, nil
}
