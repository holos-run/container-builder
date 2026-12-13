package main

import (
	"crypto/sha256"
	"encoding/base64"
	"reflect"
	"regexp"
	"strings"
	"testing"
)

func sectionNames(ss []section) []string {
	var names []string
	for _, s := range ss {
		names = append(names, s.Name)
	}
	return names
}

func TestSectionsOrder(t *testing.T) {
	link := func(title, group string) Link {
		return Link{Title: title, URL: "https://" + strings.ToLower(title) + ".example/", Group: group}
	}
	tests := []struct {
		name   string
		groups []string
		links  []Link
		want   []string
	}{
		{
			name:  "order of first appearance",
			links: []Link{link("A", "Platform"), link("B", "Apps"), link("C", "Platform")},
			want:  []string{"Platform", "Apps"},
		},
		{
			name:   "groups first, in their order",
			groups: []string{"Apps", "Platform"},
			links:  []Link{link("A", "Platform"), link("B", "Docs"), link("C", "Apps")},
			want:   []string{"Apps", "Platform", "Docs"},
		},
		{
			name:   "a group with no link is left out",
			groups: []string{"Empty", "Apps"},
			links:  []Link{link("A", "Apps")},
			want:   []string{"Apps"},
		},
		{
			name:  "no group is Other, last",
			links: []Link{link("A", ""), link("B", "Apps"), link("C", "Other")},
			want:  []string{"Apps", "Other"},
		},
		{
			name:   "groups can place Other",
			groups: []string{"Other", "Apps"},
			links:  []Link{link("A", "Apps"), link("B", "")},
			want:   []string{"Other", "Apps"},
		},
		{
			name: "no links",
			want: nil,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := sections(&Config{Cluster: "c", Groups: tt.groups, Links: tt.links})
			if names := sectionNames(got); !reflect.DeepEqual(names, tt.want) {
				t.Errorf("sections = %q, want %q", names, tt.want)
			}
		})
	}
}

func TestSectionsKeepLinkOrder(t *testing.T) {
	c := &Config{Cluster: "c", Links: []Link{
		{Title: "Z", URL: "https://z.example/", Group: "G"},
		{Title: "A", URL: "https://a.example:8443/x", Group: "G"},
		{Title: "M", URL: "https://m.example/", Group: "G"},
	}}
	ss := sections(c)
	var titles, hosts []string
	for _, l := range ss[0].Links {
		titles = append(titles, l.Title)
		hosts = append(hosts, l.Host)
	}
	if want := []string{"Z", "A", "M"}; !reflect.DeepEqual(titles, want) {
		t.Errorf("titles = %q, want %q", titles, want)
	}
	if want := []string{"z.example", "a.example:8443", "m.example"}; !reflect.DeepEqual(hosts, want) {
		t.Errorf("hosts = %q, want %q", hosts, want)
	}
}

func TestRenderEscapes(t *testing.T) {
	c := &Config{
		Cluster: `<script>alert("cluster")</script>`,
		Domain:  `a&b.example`,
		Groups:  []string{`<b>Apps</b>`},
		Links: []Link{{
			Title:       `<img src=x onerror=alert(1)>`,
			URL:         `https://a.example/?q="><script>x</script>`,
			Description: `"quoted" & <em>`,
			Group:       `<b>Apps</b>`,
		}},
	}
	b, err := Render(c, `v1<x>`)
	if err != nil {
		t.Fatal(err)
	}
	page := string(b)
	for _, bad := range []string{"<script>", "<img", "<em>", "<b>", "<x>"} {
		if strings.Contains(page, bad) {
			t.Errorf("page holds %q unescaped:\n%s", bad, page)
		}
	}
	for _, want := range []string{
		"&lt;script&gt;alert(&#34;cluster&#34;)&lt;/script&gt;",
		"a&amp;b.example",
		"&lt;img src=x onerror=alert(1)&gt;",
		"&#34;quoted&#34; &amp; &lt;em&gt;",
		"&lt;b&gt;Apps&lt;/b&gt;",
		"start v1&lt;x&gt;",
		`href="https://a.example/?q=%22%3e%3cscript%3ex%3c/script%3e"`,
	} {
		if !strings.Contains(page, want) {
			t.Errorf("page does not hold %q:\n%s", want, page)
		}
	}
}

func TestRenderPage(t *testing.T) {
	c := &Config{
		Cluster: "marina",
		Domain:  "marina.bank.internal",
		Groups:  []string{"Apps", "Platform"},
		Links: []Link{
			{Title: "Argo CD", URL: "https://argocd.marina.bank.internal/", Description: "Applications", Group: "Platform"},
			{Title: "Onyx", URL: "https://onyx.app.marina.bank.internal/", Description: "The live app", Group: "Apps"},
		},
	}
	b, err := Render(c, "v0.1.0")
	if err != nil {
		t.Fatal(err)
	}
	page := string(b)
	for _, want := range []string{
		"<title>marina</title>",
		"<h1>marina</h1>",
		`<p class="domain">marina.bank.internal</p>`,
		`<h2 id="group-1">Apps</h2>`,
		`<h2 id="group-2">Platform</h2>`,
		`<a class="card" href="https://argocd.marina.bank.internal/">`,
		`<span class="desc">Applications</span>`,
		`<span class="host">argocd.<wbr>marina.<wbr>bank.<wbr>internal</span>`,
		"Rendered by holos-run/container-builder start v0.1.0",
	} {
		if !strings.Contains(page, want) {
			t.Errorf("page does not hold %q:\n%s", want, page)
		}
	}
	if strings.Index(page, ">Apps<") > strings.Index(page, ">Platform<") {
		t.Error("Platform is before Apps")
	}
	// Nothing but the inline style: no script, and no URL other than the links.
	if regexp.MustCompile(`(?i)<script|<link rel="stylesheet"|@import|url\(|src=`).MatchString(page) {
		t.Errorf("page loads something:\n%s", page)
	}
}

func TestRenderCommands(t *testing.T) {
	c := &Config{
		Cluster: "marina",
		Links:   []Link{{Title: "Argo CD", URL: "https://argocd.marina.bank.internal/"}},
		Commands: []Command{
			{Title: "Copy the kubeconfigs", Command: "rsync -a admin:.config/holos/ ~/.config/holos/\n"},
			{Title: "Get <jeff>'s password", Description: "Sign in as jeff", Command: "kubectl get secret seabank-user-jeff -o json \\\n  | jq '.data.password' -r\n"},
		},
	}
	b, err := Render(c, "dev")
	if err != nil {
		t.Fatal(err)
	}
	page := string(b)
	for _, want := range []string{
		`<h2 id="commands">Commands</h2>`,
		`<h3 id="command-0">Copy the kubeconfigs</h3>`,
		`<pre aria-labelledby="command-0"><code>rsync -a admin:.config/holos/ ~/.config/holos/</code></pre>`,
		`<h3 id="command-1">Get &lt;jeff&gt;&#39;s password</h3>`,
		`<p class="desc">Sign in as jeff</p>`,
		"<code>kubectl get secret seabank-user-jeff -o json \\\n  | jq &#39;.data.password&#39; -r</code>",
	} {
		if !strings.Contains(page, want) {
			t.Errorf("page does not hold %q:\n%s", want, page)
		}
	}
	// Each command is a code block of its own, after the links.
	if n := strings.Count(page, "<pre "); n != 2 {
		t.Errorf("page has %d code blocks, want 2", n)
	}
	if strings.Index(page, "Argo CD") > strings.Index(page, "Commands") {
		t.Error("the commands are before the links")
	}
	if regexp.MustCompile(`(?i)<script`).MatchString(page) {
		t.Errorf("page has a script:\n%s", page)
	}
}

func TestRenderNoCommands(t *testing.T) {
	b, err := Render(&Config{Cluster: "marina"}, "dev")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(b), "Commands") {
		t.Errorf("page has a commands section with no commands:\n%s", b)
	}
}

func TestRenderNoLinks(t *testing.T) {
	b, err := Render(&Config{Cluster: "marina"}, "dev")
	if err != nil {
		t.Fatal(err)
	}
	page := string(b)
	if !strings.Contains(page, "No links yet.") {
		t.Errorf("page does not say it has no links:\n%s", page)
	}
	if strings.Contains(page, `class="domain"`) {
		t.Errorf("page shows a domain it was not given:\n%s", page)
	}
}

// The style element's content is exactly what the CSP's hash allows.
func TestStyleHash(t *testing.T) {
	b, err := Render(&Config{Cluster: "marina"}, "dev")
	if err != nil {
		t.Fatal(err)
	}
	m := regexp.MustCompile(`(?s)<style>(.*?)</style>`).FindAllSubmatch(b, -1)
	if len(m) != 1 {
		t.Fatalf("page has %d style elements, want 1", len(m))
	}
	sum := sha256.Sum256(m[0][1])
	want := "style-src 'sha256-" + base64.StdEncoding.EncodeToString(sum[:]) + "';"
	if !strings.Contains(contentSecurityPolicy, want) {
		t.Errorf("CSP %q does not hold %q", contentSecurityPolicy, want)
	}
	if strings.Contains(contentSecurityPolicy, "unsafe") {
		t.Errorf("CSP %q allows something unsafe", contentSecurityPolicy)
	}
}
