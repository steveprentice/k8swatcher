package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"strings"
	"syscall"

	"k8s.io/client-go/rest"
	"k8s.io/client-go/tools/clientcmd"

	"k8swatcher/internal/config"
	"k8swatcher/internal/events"
	"k8swatcher/internal/render"
	"k8swatcher/internal/watch"
)

type repeatableFlag []string

func (f *repeatableFlag) String() string {
	return strings.Join(*f, ",")
}

func (f *repeatableFlag) Set(value string) error {
	*f = append(*f, value)
	return nil
}

func main() {
	cfg := config.Default()

	var namespaces repeatableFlag
	var noColor bool

	flag.StringVar(&cfg.Context, "context", cfg.Context, "kubeconfig context to use")
	flag.StringVar(&cfg.Kubeconfig, "kubeconfig", cfg.Kubeconfig, "path to kubeconfig (defaults to standard search path)")
	flag.BoolVar(&cfg.AllNamespaces, "all-namespaces", cfg.AllNamespaces, "watch all namespaces")
	flag.Var(&namespaces, "namespace", "namespace to watch (repeatable, overrides --all-namespaces)")
	flag.StringVar(&cfg.Selector, "selector", cfg.Selector, "label selector applied to watched resources")
	flag.StringVar(&cfg.Mode, "mode", cfg.Mode, "event mode: curated|raw")
	flag.StringVar(&cfg.Format, "format", cfg.Format, "output format: pretty|json")
	flag.BoolVar(&cfg.WatchCore, "watch-core", cfg.WatchCore, "watch built-in workload resources, pods, and events")
	flag.BoolVar(&cfg.WatchCRDs, "watch-crds", cfg.WatchCRDs, "auto-discover and watch namespaced CRDs")
	flag.IntVar(&cfg.CRDRefreshSeconds, "crd-refresh-seconds", cfg.CRDRefreshSeconds, "CRD discovery refresh interval")
	flag.IntVar(&cfg.ResyncSeconds, "resync-seconds", cfg.ResyncSeconds, "informer resync period in seconds (0 disables)")
	flag.StringVar(&cfg.TimestampFormat, "timestamps", cfg.TimestampFormat, "timestamp format: time|rfc3339")
	flag.BoolVar(&noColor, "no-color", false, "disable ANSI colors")
	flag.Usage = usage
	flag.Parse()

	cfg.Mode = strings.ToLower(strings.TrimSpace(cfg.Mode))
	cfg.Format = strings.ToLower(strings.TrimSpace(cfg.Format))
	cfg.TimestampFormat = strings.ToLower(strings.TrimSpace(cfg.TimestampFormat))
	cfg.Namespaces = append(cfg.Namespaces, namespaces...)
	if noColor {
		cfg.Color = false
	}

	restCfg, currentContext, defaultNamespace, err := buildKubeConfig(cfg.Kubeconfig, cfg.Context)
	if err != nil {
		fmt.Fprintf(os.Stderr, "failed to load kube config: %v\n", err)
		os.Exit(1)
	}

	cfg.Normalize(defaultNamespace)
	if err := cfg.Validate(); err != nil {
		fmt.Fprintf(os.Stderr, "configuration error: %v\n", err)
		os.Exit(2)
	}

	watcher, err := watch.NewManager(cfg, restCfg)
	if err != nil {
		fmt.Fprintf(os.Stderr, "failed to initialize watcher: %v\n", err)
		os.Exit(1)
	}

	renderer := render.New(cfg.Format, os.Stdout, render.Options{
		Color:           cfg.Color,
		TimestampFormat: cfg.TimestampFormat,
	})

	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()

	renderer.Render(events.StartEvent(cfg.Mode, startSummary(currentContext, cfg)))

	for ev := range watcher.Run(ctx) {
		renderer.Render(ev)
	}
}

func buildKubeConfig(kubeconfigPath, contextOverride string) (*rest.Config, string, string, error) {
	loadingRules := clientcmd.NewDefaultClientConfigLoadingRules()
	if strings.TrimSpace(kubeconfigPath) != "" {
		loadingRules.ExplicitPath = kubeconfigPath
	}

	overrides := &clientcmd.ConfigOverrides{}
	if strings.TrimSpace(contextOverride) != "" {
		overrides.CurrentContext = contextOverride
	}

	clientCfg := clientcmd.NewNonInteractiveDeferredLoadingClientConfig(loadingRules, overrides)
	namespace, _, err := clientCfg.Namespace()
	if err != nil {
		return nil, "", "", err
	}

	restCfg, err := clientCfg.ClientConfig()
	if err != nil {
		return nil, "", "", err
	}

	rawCfg, err := clientCfg.RawConfig()
	if err != nil {
		return nil, "", "", err
	}

	ctxName := rawCfg.CurrentContext
	if strings.TrimSpace(contextOverride) != "" {
		ctxName = contextOverride
	}

	return restCfg, ctxName, namespace, nil
}

func startSummary(contextName string, cfg config.AppConfig) string {
	scope := "all namespaces"
	if !cfg.AllNamespaces {
		scope = strings.Join(cfg.Namespaces, ",")
	}

	summary := fmt.Sprintf("watching context=%s scope=%s", contextName, scope)
	if cfg.Selector != "" {
		summary += fmt.Sprintf(" selector=%q", cfg.Selector)
	}
	summary += fmt.Sprintf(" core=%t crds=%t", cfg.WatchCore, cfg.WatchCRDs)
	return summary
}

func usage() {
	fmt.Fprintf(os.Stderr, "Usage: k8swatcher [flags]\n\n")
	flag.PrintDefaults()
}
