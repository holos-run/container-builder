package main

import (
	"os"
	"strings"
	"testing"
)

func TestParseConfig(t *testing.T) {
	tests := []struct {
		name string
		yaml string
		err  string // a substring of the error, or "" for none
	}{
		{
			name: "good",
			yaml: `
cluster: marina
domain: marina.bank.internal
groups: [Apps, Platform]
links:
  - title: Onyx (live)
    url: https://onyx.app.marina.bank.internal/
    description: The live Onyx app
    group: Apps
  - title: Argo CD
    url: https://argocd.marina.bank.internal
`,
		},
		{
			name: "no links",
			yaml: "cluster: marina\n",
		},
		{
			name: "unknown top-level field",
			yaml: "cluster: marina\ncolour: blue\n",
			err:  `unknown field "colour"`,
		},
		{
			name: "unknown link field",
			yaml: "cluster: marina\nlinks:\n  - title: a\n    url: https://a.example/\n    icon: x\n",
			err:  `unknown field "icon"`,
		},
		{
			name: "duplicate key",
			yaml: "cluster: marina\ncluster: ate1\n",
			err:  `key "cluster" already set`,
		},
		{
			name: "missing cluster",
			yaml: "domain: marina.bank.internal\n",
			err:  "cluster: required",
		},
		{
			name: "empty file",
			yaml: "",
			err:  "cluster: required",
		},
		{
			name: "missing url",
			yaml: "cluster: marina\nlinks:\n  - title: a\n",
			err:  "links[0]: url: required",
		},
		{
			name: "missing title",
			yaml: "cluster: marina\nlinks:\n  - url: https://a.example/\n",
			err:  "links[0]: title: required",
		},
		{
			name: "http url",
			yaml: "cluster: marina\nlinks:\n  - title: a\n    url: http://a.example/\n",
			err:  "is not an https URL",
		},
		{
			name: "javascript url",
			yaml: "cluster: marina\nlinks:\n  - title: a\n    url: javascript:alert(1)\n",
			err:  "is not an https URL",
		},
		{
			name: "relative url",
			yaml: "cluster: marina\nlinks:\n  - title: a\n    url: /argocd\n",
			err:  "is not an https URL",
		},
		{
			name: "url without host",
			yaml: "cluster: marina\nlinks:\n  - title: a\n    url: https:///path\n",
			err:  "has no host",
		},
		{
			name: "url with userinfo",
			yaml: "cluster: marina\nlinks:\n  - title: a\n    url: https://user:secret@a.example/\n",
			err:  "user name or password",
		},
		{
			name: "url with a user name",
			yaml: "cluster: marina\nlinks:\n  - title: a\n    url: https://user@a.example/\n",
			err:  "user name or password",
		},
		{
			name: "group named twice",
			yaml: "cluster: marina\ngroups: [Apps, Apps]\n",
			err:  `"Apps" is named twice`,
		},
		{
			name: "wrong type",
			yaml: "cluster: marina\nlinks: {title: a}\n",
			err:  "cannot unmarshal",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c, err := ParseConfig([]byte(tt.yaml))
			if tt.err == "" {
				if err != nil {
					t.Fatalf("ParseConfig: %v", err)
				}
				if c.Cluster != "marina" {
					t.Errorf("cluster = %q, want marina", c.Cluster)
				}
				return
			}
			if err == nil {
				t.Fatalf("ParseConfig: no error, want one with %q", tt.err)
			}
			if !strings.Contains(err.Error(), tt.err) {
				t.Fatalf("ParseConfig: %v, want an error with %q", err, tt.err)
			}
		})
	}
}

func TestParseConfigReportsEveryError(t *testing.T) {
	_, err := ParseConfig([]byte("links:\n  - title: a\n  - url: http://b.example/\n"))
	if err == nil {
		t.Fatal("no error")
	}
	for _, want := range []string{"cluster: required", "links[0]: url: required", "links[1]: title: required", "links[1]: url:"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q does not say %q", err, want)
		}
	}
}

func TestExample(t *testing.T) {
	data, err := os.ReadFile("example.yaml")
	if err != nil {
		t.Fatal(err)
	}
	c, err := ParseConfig(data)
	if err != nil {
		t.Fatalf("example.yaml: %v", err)
	}
	if len(c.Links) != 9 {
		t.Errorf("example.yaml has %d links, want 9", len(c.Links))
	}
}
