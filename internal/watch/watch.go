package watch

import (
	"context"
	"fmt"
	"sync"
	"time"

	apiextclient "k8s.io/apiextensions-apiserver/pkg/client/clientset/clientset"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/client-go/discovery"
	"k8s.io/client-go/dynamic"
	dynamicinformer "k8s.io/client-go/dynamic/dynamicinformer"
	"k8s.io/client-go/rest"
	"k8s.io/client-go/tools/cache"

	"k8swatcher/internal/config"
	"k8swatcher/internal/events"
	"k8swatcher/internal/model"
)

type Manager struct {
	cfg        config.AppConfig
	dynamic    dynamic.Interface
	disco      discovery.DiscoveryInterface
	apiext     apiextclient.Interface
	namespaces []string
	resync     time.Duration

	mu       sync.Mutex
	watchers map[string]*resourceWatcher
	wg       sync.WaitGroup

	out  chan model.Event
	done <-chan struct{}
}

type resourceWatcher struct {
	desc      events.ResourceDescriptor
	namespace string
	factory   dynamicinformer.DynamicSharedInformerFactory
	informer  cache.SharedIndexInformer
	stopCh    chan struct{}
}

func NewManager(cfg config.AppConfig, restCfg *rest.Config) (*Manager, error) {
	dynClient, err := dynamic.NewForConfig(restCfg)
	if err != nil {
		return nil, fmt.Errorf("create dynamic client: %w", err)
	}

	discoClient, err := discovery.NewDiscoveryClientForConfig(restCfg)
	if err != nil {
		return nil, fmt.Errorf("create discovery client: %w", err)
	}

	apiextClient, err := apiextclient.NewForConfig(restCfg)
	if err != nil {
		return nil, fmt.Errorf("create apiextensions client: %w", err)
	}

	namespaces := []string{""}
	if !cfg.AllNamespaces {
		namespaces = append([]string(nil), cfg.Namespaces...)
	}

	resync := time.Duration(cfg.ResyncSeconds) * time.Second

	return &Manager{
		cfg:        cfg,
		dynamic:    dynClient,
		disco:      discoClient,
		apiext:     apiextClient,
		namespaces: namespaces,
		resync:     resync,
		watchers:   make(map[string]*resourceWatcher),
	}, nil
}

func (m *Manager) Run(ctx context.Context) <-chan model.Event {
	out := make(chan model.Event, 1024)
	m.out = out
	m.done = ctx.Done()

	go m.run(ctx)
	return out
}

func (m *Manager) run(ctx context.Context) {
	defer close(m.out)

	if m.cfg.WatchCore {
		defs, err := discoverCoreResources(m.disco)
		if err != nil {
			m.emit(events.ErrorEvent(m.cfg.Mode, err))
		}
		for _, desc := range defs {
			for _, ns := range targetNamespaces(desc, m.namespaces) {
				m.startWatcher(desc, ns)
			}
		}
	}

	if m.cfg.WatchCRDs {
		m.refreshCRDWatchers(ctx)
	}

	var ticker *time.Ticker
	if m.cfg.WatchCRDs {
		ticker = time.NewTicker(time.Duration(m.cfg.CRDRefreshSeconds) * time.Second)
		defer ticker.Stop()
	}

	for {
		select {
		case <-ctx.Done():
			m.stopAllWatchers()
			m.wg.Wait()
			return
		case <-tickerCh(ticker):
			m.refreshCRDWatchers(ctx)
		}
	}
}

func targetNamespaces(desc events.ResourceDescriptor, namespaces []string) []string {
	if !desc.Namespaced {
		return []string{""}
	}
	return namespaces
}

func (m *Manager) startWatcher(desc events.ResourceDescriptor, namespace string) {
	key := desc.Key(namespace)

	m.mu.Lock()
	if _, ok := m.watchers[key]; ok {
		m.mu.Unlock()
		return
	}
	m.mu.Unlock()

	watchNS := namespace
	if watchNS == "" {
		watchNS = metav1.NamespaceAll
	}

	factory := dynamicinformer.NewFilteredDynamicSharedInformerFactory(m.dynamic, m.resync, watchNS, func(options *metav1.ListOptions) {
		if m.cfg.Selector != "" {
			options.LabelSelector = m.cfg.Selector
		}
	})
	informer := factory.ForResource(desc.GVR).Informer()

	watcher := &resourceWatcher{
		desc:      desc,
		namespace: namespace,
		factory:   factory,
		informer:  informer,
		stopCh:    make(chan struct{}),
	}

	if err := informer.SetWatchErrorHandler(func(r *cache.Reflector, err error) {
		wrapped := fmt.Errorf("watch %s failed: %w", key, err)
		m.emit(events.ErrorEvent(m.cfg.Mode, wrapped))
	}); err != nil {
		m.emit(events.ErrorEvent(m.cfg.Mode, fmt.Errorf("set watch error handler for %s: %w", key, err)))
	}

	informer.AddEventHandler(cache.ResourceEventHandlerFuncs{
		AddFunc: func(obj interface{}) {
			newObj := toUnstructured(obj)
			if newObj == nil {
				return
			}
			ev, ok := events.BuildEvent(m.cfg.Mode, model.ActionAdded, desc, nil, newObj)
			if ok {
				m.emit(ev)
			}
		},
		UpdateFunc: func(oldObj, newObj interface{}) {
			oldU := toUnstructured(oldObj)
			newU := toUnstructured(newObj)
			if oldU == nil || newU == nil {
				return
			}
			if oldU.GetResourceVersion() == newU.GetResourceVersion() {
				return
			}
			ev, ok := events.BuildEvent(m.cfg.Mode, model.ActionUpdated, desc, oldU, newU)
			if ok {
				m.emit(ev)
			}
		},
		DeleteFunc: func(obj interface{}) {
			oldU := toUnstructured(obj)
			if oldU == nil {
				return
			}
			ev, ok := events.BuildEvent(m.cfg.Mode, model.ActionDeleted, desc, oldU, nil)
			if ok {
				m.emit(ev)
			}
		},
	})

	m.mu.Lock()
	m.watchers[key] = watcher
	m.mu.Unlock()

	m.wg.Add(1)
	go func() {
		defer m.wg.Done()
		informer.Run(watcher.stopCh)
	}()

	m.wg.Add(1)
	go func() {
		defer m.wg.Done()
		if !cache.WaitForCacheSync(watcher.stopCh, informer.HasSynced) {
			m.emit(events.ErrorEvent(m.cfg.Mode, fmt.Errorf("cache sync failed for %s", key)))
		}
	}()
}

func (m *Manager) refreshCRDWatchers(ctx context.Context) {
	defs, err := discoverCRDResources(ctx, m.apiext)
	if err != nil {
		m.emit(events.ErrorEvent(m.cfg.Mode, fmt.Errorf("discover CRDs: %w", err)))
		return
	}

	desired := make(map[string]events.ResourceDescriptor)
	for _, desc := range defs {
		for _, ns := range targetNamespaces(desc, m.namespaces) {
			desired[desc.Key(ns)] = desc
		}
	}

	m.mu.Lock()
	current := make(map[string]*resourceWatcher, len(m.watchers))
	for k, w := range m.watchers {
		current[k] = w
	}
	m.mu.Unlock()

	for key, watcher := range current {
		if !watcher.desc.IsCRD {
			continue
		}
		if _, ok := desired[key]; ok {
			continue
		}
		m.stopWatcher(key)
	}

	for key, desc := range desired {
		if _, ok := current[key]; ok {
			continue
		}
		namespace := extractNamespaceFromKey(desc.GVR, key)
		m.startWatcher(desc, namespace)
	}
}

func extractNamespaceFromKey(gvr schema.GroupVersionResource, key string) string {
	prefix := gvr.String() + "/"
	if len(key) <= len(prefix) || key[:len(prefix)] != prefix {
		return ""
	}
	return key[len(prefix):]
}

func (m *Manager) stopWatcher(key string) {
	m.mu.Lock()
	watcher, ok := m.watchers[key]
	if !ok {
		m.mu.Unlock()
		return
	}
	delete(m.watchers, key)
	m.mu.Unlock()

	close(watcher.stopCh)
}

func (m *Manager) stopAllWatchers() {
	m.mu.Lock()
	keys := make([]string, 0, len(m.watchers))
	for key := range m.watchers {
		keys = append(keys, key)
	}
	m.mu.Unlock()

	for _, key := range keys {
		m.stopWatcher(key)
	}
}

func (m *Manager) emit(ev model.Event) {
	select {
	case m.out <- ev:
	case <-m.done:
	}
}

func tickerCh(ticker *time.Ticker) <-chan time.Time {
	if ticker == nil {
		return nil
	}
	return ticker.C
}

func toUnstructured(obj interface{}) *unstructured.Unstructured {
	switch v := obj.(type) {
	case *unstructured.Unstructured:
		return v
	case unstructured.Unstructured:
		copy := v
		return &copy
	case cache.DeletedFinalStateUnknown:
		return toUnstructured(v.Obj)
	case *cache.DeletedFinalStateUnknown:
		if v == nil {
			return nil
		}
		return toUnstructured(v.Obj)
	default:
		return nil
	}
}

func gvr(group, version, resource string) schema.GroupVersionResource {
	return schema.GroupVersionResource{Group: group, Version: version, Resource: resource}
}
