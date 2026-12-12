package main

import (
	"errors"
	"os"
)

type settings struct {
	backendURL          string
	backendPublicURL    string
	publicURL           string
	addr                string
	metricsAddr         string
	introspectionSecret string
}

func loadSettings() (settings, error) {
	backendURL := env("BACKEND_BASE_URL", "http://localhost:8080")
	s := settings{
		backendURL:       backendURL,
		backendPublicURL: env("BACKEND_PUBLIC_URL", backendURL),
		publicURL:        env("MCP_PUBLIC_URL", "http://localhost:8087"),
		addr:             env("LISTEN_ADDR", ":8087"),
		// Metrics get their own port so the public Service/ingress, which only
		// targets LISTEN_ADDR, can never serve them. The scraper reaches this port
		// on the pod IP directly.
		metricsAddr:         env("METRICS_ADDR", ":9090"),
		introspectionSecret: os.Getenv("MCP_INTROSPECTION_SECRET"),
	}
	if s.introspectionSecret == "" {
		return settings{}, errors.New("MCP_INTROSPECTION_SECRET is required")
	}
	return s, nil
}

func env(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
