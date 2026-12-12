package main

import (
	"cmp"
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/Netflix/go-env"
)

type settings struct {
	backendURL          string
	backendPublicURL    string
	publicURL           string
	addr                string
	metricsAddr         string
	introspectionSecret string
}

// rawEnv is every variable the server reads. go-env skips unexported fields
// without an error, so they are all exported.
type rawEnv struct {
	BackendURL       string `env:"BACKEND_BASE_URL"`
	BackendPublicURL string `env:"BACKEND_PUBLIC_URL"`
	PublicURL        string `env:"MCP_PUBLIC_URL"`
	Addr             string `env:"LISTEN_ADDR"`
	// Metrics get their own port so the public Service/ingress, which only
	// targets LISTEN_ADDR, can never serve them. The scraper reaches this port
	// on the pod IP directly.
	MetricsAddr         string `env:"METRICS_ADDR"`
	IntrospectionSecret string `env:"MCP_INTROSPECTION_SECRET"`
}

// loadSettings reads the environment. A variable set to "" counts as unset;
// values are not trimmed.
func loadSettings() (settings, error) {
	// Not env.EnvironToEnvSet, which fails on an entry that has no "=".
	set := env.EnvSet{}
	for _, kv := range os.Environ() {
		if k, v, ok := strings.Cut(kv, "="); ok {
			set[k] = v
		}
	}
	var raw rawEnv
	if err := env.Unmarshal(set, &raw); err != nil {
		return settings{}, fmt.Errorf("read environment: %w", err)
	}
	if raw.IntrospectionSecret == "" {
		return settings{}, errors.New("MCP_INTROSPECTION_SECRET is required")
	}
	backendURL := cmp.Or(raw.BackendURL, "http://localhost:8080")
	return settings{
		backendURL:          backendURL,
		backendPublicURL:    cmp.Or(raw.BackendPublicURL, backendURL),
		publicURL:           cmp.Or(raw.PublicURL, "http://localhost:8087"),
		addr:                cmp.Or(raw.Addr, ":8087"),
		metricsAddr:         cmp.Or(raw.MetricsAddr, ":9090"),
		introspectionSecret: raw.IntrospectionSecret,
	}, nil
}
