package main

import (
	"os"
	"strings"
	"testing"
)

var settingsKeys = []string{
	"BACKEND_BASE_URL", "BACKEND_PUBLIC_URL", "MCP_PUBLIC_URL",
	"LISTEN_ADDR", "METRICS_ADDR", "MCP_INTROSPECTION_SECRET",
}

// onlyEnv removes every variable loadSettings reads, then sets vars.
func onlyEnv(t *testing.T, vars map[string]string) {
	t.Helper()
	for _, k := range settingsKeys {
		t.Setenv(k, "") // so the test restores it
		if err := os.Unsetenv(k); err != nil {
			t.Fatal(err)
		}
	}
	for k, v := range vars {
		t.Setenv(k, v)
	}
}

func TestLoadSettings(t *testing.T) {
	defaults := settings{
		backendURL: "http://localhost:8080", backendPublicURL: "http://localhost:8080",
		publicURL: "http://localhost:8087", addr: ":8087", metricsAddr: ":9090", introspectionSecret: "s3cret",
	}
	for name, tc := range map[string]struct {
		vars map[string]string
		want settings
	}{
		"unset means default": {map[string]string{"MCP_INTROSPECTION_SECRET": "s3cret"}, defaults},
		"empty means default": {map[string]string{
			"BACKEND_BASE_URL": "", "BACKEND_PUBLIC_URL": "", "MCP_PUBLIC_URL": "",
			"LISTEN_ADDR": "", "METRICS_ADDR": "", "MCP_INTROSPECTION_SECRET": "s3cret",
		}, defaults},
		"every variable reaches its field": {
			map[string]string{
				"BACKEND_BASE_URL": "http://api:1", "BACKEND_PUBLIC_URL": "https://api.example",
				"MCP_PUBLIC_URL": "https://mcp.example", "LISTEN_ADDR": ":2", "METRICS_ADDR": ":3",
				"MCP_INTROSPECTION_SECRET": "other",
			},
			settings{"http://api:1", "https://api.example", "https://mcp.example", ":2", ":3", "other"},
		},
		"the public backend URL follows the private one": {
			map[string]string{"BACKEND_BASE_URL": "http://api:1", "MCP_INTROSPECTION_SECRET": "s3cret"},
			settings{"http://api:1", "http://api:1", "http://localhost:8087", ":8087", ":9090", "s3cret"},
		},
		// The secret must match the backend's byte for byte, so nothing is trimmed.
		"values are taken as they are": {
			map[string]string{"LISTEN_ADDR": " :2", "MCP_INTROSPECTION_SECRET": " s3cret "},
			settings{"http://localhost:8080", "http://localhost:8080", "http://localhost:8087", " :2", ":9090", " s3cret "},
		},
	} {
		t.Run(name, func(t *testing.T) {
			onlyEnv(t, tc.vars)
			got, err := loadSettings()
			if err != nil {
				t.Fatal(err)
			}
			if got != tc.want {
				t.Errorf("got  %+v\nwant %+v", got, tc.want)
			}
		})
	}
}

func TestLoadSettingsRequiresTheIntrospectionSecret(t *testing.T) {
	for name, vars := range map[string]map[string]string{"unset": nil, "empty": {"MCP_INTROSPECTION_SECRET": ""}} {
		t.Run(name, func(t *testing.T) {
			onlyEnv(t, vars)
			if _, err := loadSettings(); err == nil || !strings.Contains(err.Error(), "MCP_INTROSPECTION_SECRET") {
				t.Errorf("got %v, want an error naming the variable", err)
			}
		})
	}
}
