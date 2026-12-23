package archtest

import (
	"fmt"
	"io/fs"
	"os"
	"path"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// docsRoot is the docs site's source folder, from this package's folder.
const docsRoot = "../../docs"

// TestDocsMatchDomains checks the docs site's architecture pages against the domains under internal/ (#23): each
// domain has its page, a row in the components page's Domains table and a link in its diagram, and each row names
// a real domain. A new domain can't land without its docs, and a removed one can't stay in them.
func TestDocsMatchDomains(t *testing.T) {
	for _, problem := range docsDomainProblems(docsRoot+"/architecture", findDomains(t, "..")) {
		t.Error(problem)
	}
}

// TestDiagramLinks checks every Mermaid `click` link in the docs (#23). MkDocs strict mode checks Markdown links but
// can't see inside a diagram, so a renamed page would leave a box linking nowhere.
func TestDiagramLinks(t *testing.T) {
	problems, err := diagramLinkProblems(docsRoot)
	if err != nil {
		t.Fatal(err)
	}
	for _, problem := range problems {
		t.Error(problem)
	}
}

var (
	domainRowRe = regexp.MustCompile("^\\| `([a-z0-9]+)` \\|")
	clickRe     = regexp.MustCompile(`^\s*click \S+ "([^"]+)"`)
	headingRe   = regexp.MustCompile(`^#{1,6} (.+)$`)
)

// docsDomainProblems compares the architecture pages in dir with domains.
func docsDomainProblems(dir string, domains []string) []string {
	var problems []string
	fsys := os.DirFS(dir)
	components, err := fs.ReadFile(fsys, "components.md")
	if err != nil {
		return []string{err.Error()}
	}
	rows, diagram := componentsParts(string(components))
	for _, domain := range domains {
		if _, err := fs.Stat(fsys, domain+".md"); err != nil {
			problems = append(problems, fmt.Sprintf("domain %s has no page docs/architecture/%s.md", domain, domain))
		}
		if !slices.Contains(rows, domain) {
			problems = append(problems, fmt.Sprintf("domain %s has no row in components.md's Domains table", domain))
		}
		if !strings.Contains(diagram, `"../`+domain+`/"`) {
			problems = append(problems, fmt.Sprintf("domain %s has no box linking to its page in components.md's diagram", domain))
		}
	}
	for _, row := range rows {
		if !slices.Contains(domains, row) {
			problems = append(problems, fmt.Sprintf("components.md's Domains table names %s, which isn't a domain under internal/", row))
		}
	}
	return problems
}

// componentsParts returns the domain names in the components page's Domains table, and its Mermaid diagrams.
func componentsParts(src string) (rows []string, diagram string) {
	section := ""
	inMermaid := false
	var mermaid strings.Builder
	for line := range strings.SplitSeq(src, "\n") {
		switch {
		case strings.HasPrefix(line, "```"):
			inMermaid = line == "```mermaid"
		case inMermaid:
			mermaid.WriteString(line + "\n")
		case strings.HasPrefix(line, "## "):
			section = line
		case section == "## Domains":
			if match := domainRowRe.FindStringSubmatch(line); match != nil {
				rows = append(rows, match[1])
			}
		}
	}
	return rows, mermaid.String()
}

// diagramLinkProblems returns each Mermaid click link under root whose page, or heading anchor, doesn't exist.
// Links resolve as MkDocs serves pages: docs/a/b.md is at a/b/, so "../c/" from it means docs/a/c.md.
func diagramLinkProblems(root string) ([]string, error) {
	fsys := os.DirFS(root)
	var problems []string
	err := fs.WalkDir(fsys, ".", func(file string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() || path.Ext(file) != ".md" {
			return err
		}
		links, err := clickLinks(fsys, file)
		if err != nil {
			return err
		}
		for _, link := range links {
			if problem := checkLink(fsys, file, link.target); problem != "" {
				problems = append(problems, fmt.Sprintf("%s:%d: diagram link %q %s", file, link.line, link.target, problem))
			}
		}
		return nil
	})
	return problems, err
}

type clickLink struct {
	line   int
	target string
}

// clickLinks returns the click links inside file's Mermaid blocks.
func clickLinks(fsys fs.FS, file string) ([]clickLink, error) {
	src, err := fs.ReadFile(fsys, file)
	if err != nil {
		return nil, err
	}
	var links []clickLink
	inMermaid := false
	for i, line := range strings.Split(string(src), "\n") {
		if strings.HasPrefix(line, "```") {
			inMermaid = line == "```mermaid"
			continue
		}
		if match := clickRe.FindStringSubmatch(line); match != nil && inMermaid {
			links = append(links, clickLink{line: i + 1, target: match[1]})
		}
	}
	return links, nil
}

// checkLink returns why target, linked from page, doesn't resolve, or "" if it does. Links off the site pass.
func checkLink(fsys fs.FS, page string, target string) string {
	if strings.Contains(target, "://") || strings.HasPrefix(target, "mailto:") {
		return ""
	}
	urlPath, anchor, _ := strings.Cut(target, "#")
	pageURL := strings.TrimSuffix(strings.TrimSuffix(page, ".md"), "index") // a/b.md is served at a/b/
	dest := path.Clean(path.Join(pageURL, urlPath))                         // an anchor-only link resolves to the page itself
	var file string
	for _, candidate := range []string{dest + ".md", path.Join(dest, "index.md")} {
		if _, err := fs.Stat(fsys, candidate); err == nil {
			file = candidate
			break
		}
	}
	if file == "" {
		return "points to no page"
	}
	if anchor == "" {
		return ""
	}
	src, err := fs.ReadFile(fsys, file)
	if err != nil {
		return err.Error()
	}
	for line := range strings.SplitSeq(string(src), "\n") {
		if match := headingRe.FindStringSubmatch(line); match != nil && slugify(match[1]) == anchor {
			return ""
		}
	}
	return "points to no heading in " + file
}

// slugify makes a heading's anchor the way MkDocs' toc extension does: drop everything but letters, digits,
// underscores, spaces and hyphens, lowercase, and join the words with single hyphens.
func slugify(heading string) string {
	var builder strings.Builder
	for _, char := range strings.ToLower(heading) {
		switch {
		case char >= 'a' && char <= 'z', char >= '0' && char <= '9', char == '_', char == '-', char == ' ':
			builder.WriteRune(char)
		}
	}
	return strings.Join(strings.FieldsFunc(builder.String(), func(char rune) bool { return char == ' ' || char == '-' }), "-")
}
