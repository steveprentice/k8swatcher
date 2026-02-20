package config

import (
	"fmt"
	"sort"
	"strings"

	"k8swatcher/internal/model"
)

type AppConfig struct {
	Context           string
	Kubeconfig        string
	AllNamespaces     bool
	Namespaces        []string
	Selector          string
	Mode              string
	Format            string
	WatchCore         bool
	WatchCRDs         bool
	CRDRefreshSeconds int
	ResyncSeconds     int
	Color             bool
	TimestampFormat   string
}

func Default() AppConfig {
	return AppConfig{
		AllNamespaces:     true,
		Mode:              model.ModeCurated,
		Format:            model.FormatPretty,
		WatchCore:         true,
		WatchCRDs:         true,
		CRDRefreshSeconds: 120,
		ResyncSeconds:     0,
		Color:             true,
		TimestampFormat:   "time",
	}
}

func (c AppConfig) Validate() error {
	switch c.Mode {
	case model.ModeCurated, model.ModeRaw:
	default:
		return fmt.Errorf("invalid mode %q (expected curated or raw)", c.Mode)
	}

	switch c.Format {
	case model.FormatPretty, model.FormatJSON:
	default:
		return fmt.Errorf("invalid format %q (expected pretty or json)", c.Format)
	}

	switch c.TimestampFormat {
	case "time", "rfc3339":
	default:
		return fmt.Errorf("invalid timestamp format %q (expected time or rfc3339)", c.TimestampFormat)
	}

	if c.CRDRefreshSeconds <= 0 {
		return fmt.Errorf("crd-refresh-seconds must be > 0")
	}
	if c.ResyncSeconds < 0 {
		return fmt.Errorf("resync-seconds must be >= 0")
	}
	if !c.WatchCore && !c.WatchCRDs {
		return fmt.Errorf("at least one of --watch-core or --watch-crds must be enabled")
	}

	return nil
}

func (c *AppConfig) Normalize(defaultNamespace string) {
	ns := make([]string, 0, len(c.Namespaces))
	seen := make(map[string]struct{}, len(c.Namespaces))
	for _, n := range c.Namespaces {
		n = strings.TrimSpace(n)
		if n == "" {
			continue
		}
		if _, ok := seen[n]; ok {
			continue
		}
		seen[n] = struct{}{}
		ns = append(ns, n)
	}
	sort.Strings(ns)
	c.Namespaces = ns

	if len(c.Namespaces) > 0 {
		c.AllNamespaces = false
		return
	}

	if !c.AllNamespaces {
		ns := strings.TrimSpace(defaultNamespace)
		if ns == "" {
			ns = "default"
		}
		c.Namespaces = []string{ns}
	}
}

func (c AppConfig) ResyncDurationSeconds() int {
	if c.ResyncSeconds <= 0 {
		return 0
	}
	return c.ResyncSeconds
}
