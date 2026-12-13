package main

import (
	"bytes"
	"crypto/sha256"
	_ "embed"
	"encoding/base64"
	"html/template"
	"net/url"
	"strconv"
	"strings"
)

//go:embed page.html.tmpl
var pageTemplate string

//go:embed page.css
var pageCSS string

var page = template.Must(template.New("page").Parse(pageTemplate))

// styleHash is the CSP source of the page's one inline style element.
var styleHash = func() string {
	sum := sha256.Sum256([]byte(pageCSS))
	return "'sha256-" + base64.StdEncoding.EncodeToString(sum[:]) + "'"
}()

// contentSecurityPolicy lets the page load nothing but its own inline style:
// no script, no font, no frame and no request to another origin.
var contentSecurityPolicy = "default-src 'none'; style-src " + styleHash +
	"; img-src data:; base-uri 'none'; form-action 'none'; frame-ancestors 'none'"

type pageData struct {
	Cluster     string
	Domain      string
	Sections    []section
	Commands    []pageCommand
	Cert        *Certificate
	CertPath    string
	ProfilePath string
	Version     string
	CSS         template.CSS
}

type section struct {
	Name  string
	ID    string
	Links []pageLink
}

type pageLink struct {
	Link
	Host string
	// HostParts are the labels of Host, which the page joins with a break
	// opportunity after each dot, so a long host name wraps at a dot rather
	// than at a dash.
	HostParts []string
}

// pageCommand is a command with the trailing line ending of its text
// trimmed, so its code block ends on its last line, as YAML's block scalar
// gives a final line ending.
type pageCommand struct {
	Command
	Text string
}

func commands(c *Config) []pageCommand {
	out := make([]pageCommand, 0, len(c.Commands))
	for _, cmd := range c.Commands {
		out = append(out, pageCommand{Command: cmd, Text: strings.TrimRight(cmd.Command, "\n")})
	}
	return out
}

// sections groups the links: first the groups c.Groups names, in its order,
// then the others in the order their first link appears, with "Other", for
// links that name no group, last unless c.Groups places it. A group with no
// link is left out.
func sections(c *Config) []section {
	byGroup := make(map[string][]pageLink)
	var order []string
	for _, l := range c.Links {
		g := l.Group
		if g == "" {
			g = OtherGroup
		}
		if _, ok := byGroup[g]; !ok {
			order = append(order, g)
		}
		pl := pageLink{Link: l}
		if u, err := url.Parse(l.URL); err == nil {
			pl.Host = u.Host
			pl.HostParts = strings.Split(u.Host, ".")
		}
		byGroup[g] = append(byGroup[g], pl)
	}

	var names []string
	placed := make(map[string]bool)
	for _, g := range c.Groups {
		if _, ok := byGroup[g]; ok && !placed[g] {
			names = append(names, g)
			placed[g] = true
		}
	}
	other := false
	for _, g := range order {
		switch {
		case placed[g]:
		case g == OtherGroup:
			other = true
		default:
			names = append(names, g)
		}
	}
	if other {
		names = append(names, OtherGroup)
	}

	out := make([]section, 0, len(names))
	for i, g := range names {
		out = append(out, section{Name: g, ID: "group-" + strconv.Itoa(i+1), Links: byGroup[g]})
	}
	return out
}

// Render renders the page of c.
func Render(c *Config, version string) ([]byte, error) {
	var buf bytes.Buffer
	err := page.Execute(&buf, pageData{
		Cluster:  c.Cluster,
		Domain:   c.Domain,
		Sections: sections(c),
		Commands: commands(c),
		Cert:     c.Certificate,
		// Relative, without the leading slash, so the links stay on the
		// page's own host.
		CertPath:    strings.TrimPrefix(CertificatePath, "/"),
		ProfilePath: strings.TrimPrefix(ProfilePath, "/"),
		Version:     version,
		CSS:         template.CSS(pageCSS),
	})
	if err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}
