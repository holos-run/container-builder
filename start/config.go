package main

import (
	"errors"
	"fmt"
	"net/url"
	"os"
	"strings"

	"sigs.k8s.io/yaml"
)

// Config is the data file the cluster mounts, /etc/start/start.yaml. The
// distro renders it into a ConfigMap. README.md documents it.
type Config struct {
	// Cluster is the cluster's name, the page's heading.
	Cluster string `json:"cluster"`
	// Domain is the cluster's ingress domain, shown under the heading.
	Domain string `json:"domain,omitempty"`
	// Groups optionally orders the groups on the page. A group it does not
	// name follows those it does, in the order its first link appears.
	Groups []string `json:"groups,omitempty"`
	// Links are the page's links, in the order they appear in each group.
	Links []Link `json:"links,omitempty"`
	// Commands are shell commands the page shows after the links, each in a
	// code block of its own, in order.
	Commands []Command `json:"commands,omitempty"`
}

// Command is one shell command on the page, such as the one that gets a
// person's password on the cluster.
type Command struct {
	// Title is the command's heading. Required.
	Title string `json:"title"`
	// Description is one line about it.
	Description string `json:"description,omitempty"`
	// Command is the command's text, shown as given: it may run over many
	// lines. Required.
	Command string `json:"command"`
}

// Link is one link on the page.
type Link struct {
	// Title is the link's text. Required.
	Title string `json:"title"`
	// URL is where it goes, an absolute https URL. Required.
	URL string `json:"url"`
	// Description is one line about it.
	Description string `json:"description,omitempty"`
	// Group is the section of the page it is in. A link with none is in the
	// group "Other".
	Group string `json:"group,omitempty"`
}

// OtherGroup is the group of a link that names none.
const OtherGroup = "Other"

// ParseConfig reads a Config from YAML, refusing a field it does not know, a
// key given twice, and a Config that Validate refuses.
func ParseConfig(data []byte) (*Config, error) {
	var c Config
	if err := yaml.UnmarshalStrict(data, &c); err != nil {
		return nil, err
	}
	if err := c.Validate(); err != nil {
		return nil, err
	}
	return &c, nil
}

// LoadConfig reads and parses the Config at path.
func LoadConfig(path string) (*Config, []byte, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, nil, err
	}
	c, err := ParseConfig(data)
	if err != nil {
		return nil, data, fmt.Errorf("%s: %w", path, err)
	}
	return c, data, nil
}

// Validate checks that the cluster has a name, that the groups are named once
// each, that each link has a title and an absolute https URL, and that each
// command has a title and a command.
func (c *Config) Validate() error {
	var errs []error
	if strings.TrimSpace(c.Cluster) == "" {
		errs = append(errs, errors.New("cluster: required"))
	}
	seen := make(map[string]bool, len(c.Groups))
	for i, g := range c.Groups {
		switch {
		case strings.TrimSpace(g) == "":
			errs = append(errs, fmt.Errorf("groups[%d]: empty", i))
		case seen[g]:
			errs = append(errs, fmt.Errorf("groups[%d]: %q is named twice", i, g))
		}
		seen[g] = true
	}
	for i, l := range c.Links {
		if strings.TrimSpace(l.Title) == "" {
			errs = append(errs, fmt.Errorf("links[%d]: title: required", i))
		}
		if err := checkURL(l.URL); err != nil {
			errs = append(errs, fmt.Errorf("links[%d]: url: %w", i, err))
		}
	}
	for i, cmd := range c.Commands {
		if strings.TrimSpace(cmd.Title) == "" {
			errs = append(errs, fmt.Errorf("commands[%d]: title: required", i))
		}
		if strings.TrimSpace(cmd.Command) == "" {
			errs = append(errs, fmt.Errorf("commands[%d]: command: required", i))
		}
	}
	return errors.Join(errs...)
}

func checkURL(s string) error {
	if s == "" {
		return errors.New("required")
	}
	u, err := url.Parse(s)
	if err != nil {
		return err
	}
	if u.Scheme != "https" {
		return fmt.Errorf("%q is not an https URL", s)
	}
	if u.Host == "" {
		return fmt.Errorf("%q has no host", s)
	}
	if u.User != nil {
		return errors.New("a URL with a user name or password is not allowed")
	}
	return nil
}
