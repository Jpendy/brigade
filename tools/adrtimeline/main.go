// Command adrtimeline generates docs/adr/timeline.md, the docs site's decision timeline (#23), from the ADR files:
// each one's title, Status and Date lines, and the dated bullets under its `## Amendments` (ADR-0004). The timeline
// is never written by hand, so it can't drift from the ADRs. It also fails an ADR that records no options considered.
//
// With -check it writes nothing and exits 1 if the committed file differs from what it would generate. CI runs that
// (task lint), so an ADR change that skips `task docs:timeline` fails.
package main

import (
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

var (
	fileRe      = regexp.MustCompile(`^(\d{4})-[a-z0-9-]+\.md$`)
	titleRe     = regexp.MustCompile(`^# ADR-(\d{4}): (.+)$`)
	statusRe    = regexp.MustCompile(`^- \*\*Status:\*\* (.+)$`)
	dateRe      = regexp.MustCompile(`^- \*\*Date:\*\* (\d{4}-\d{2}-\d{2})$`)
	amendmentRe = regexp.MustCompile(`^- \*\*(\d{4}-\d{2}-\d{2}):\*\* (.+)$`)
	adrRefRe    = regexp.MustCompile(`ADR-(\d{4})`)
)

// adr is what the timeline needs from one ADR file.
type adr struct {
	num, title, file, status, date string
	amendments                     []amendment
}

type amendment struct{ date, text string }

func main() {
	dir := flag.String("dir", "docs/adr", "folder holding the ADR files")
	check := flag.Bool("check", false, "write nothing; exit 1 if the timeline is out of date")
	flag.Parse()
	if err := run(*dir, *check); err != nil {
		fmt.Fprintln(os.Stderr, "adrtimeline:", err)
		os.Exit(1)
	}
}

// run generates the timeline from the ADRs in dir and writes it to dir/timeline.md, or with check compares instead.
func run(dir string, check bool) error {
	fsys := os.DirFS(dir)
	adrs, err := load(fsys)
	if err != nil {
		return err
	}
	out, err := render(adrs)
	if err != nil {
		return err
	}
	path := filepath.Join(dir, "timeline.md")
	if !check {
		return os.WriteFile(path, []byte(out), 0o600) // git records files as 644 whatever the local mode
	}
	cur, err := fs.ReadFile(fsys, "timeline.md")
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	if string(cur) != out {
		return fmt.Errorf("%s is out of date with the ADRs: run `task docs:timeline` and commit it", path)
	}
	return nil
}

// load parses every ADR file (NNNN-name.md) in fsys, in number order.
func load(fsys fs.FS) ([]adr, error) {
	entries, err := fs.ReadDir(fsys, ".")
	if err != nil {
		return nil, err
	}
	var adrs []adr
	for _, entry := range entries {
		if entry.IsDir() || !fileRe.MatchString(entry.Name()) {
			continue
		}
		src, err := fs.ReadFile(fsys, entry.Name())
		if err != nil {
			return nil, err
		}
		record, err := parse(entry.Name(), string(src))
		if err != nil {
			return nil, fmt.Errorf("%s: %w", entry.Name(), err)
		}
		adrs = append(adrs, record)
	}
	if len(adrs) == 0 {
		return nil, errors.New("no ADR files found")
	}
	return adrs, nil
}

// parse reads one ADR. The title, Status and Date lines are required, and the file's number must match its title's.
// So is a record of the options considered: an `## Options considered` section, or (for ADRs accepted before that
// section existed) an amendment starting "Options considered" (#23).
func parse(file string, src string) (adr, error) {
	record := adr{file: file}
	inAmendments, hasOptions := false, false
	for line := range strings.SplitSeq(strings.ReplaceAll(src, "\r\n", "\n"), "\n") {
		if strings.HasPrefix(line, "## ") {
			inAmendments = line == "## Amendments"
			hasOptions = hasOptions || line == "## Options considered"
			continue
		}
		if match := titleRe.FindStringSubmatch(line); match != nil && record.num == "" {
			record.num, record.title = match[1], match[2]
		} else if match := statusRe.FindStringSubmatch(line); match != nil && record.status == "" {
			record.status = match[1]
		} else if match := dateRe.FindStringSubmatch(line); match != nil && record.date == "" {
			record.date = match[1]
		} else if match := amendmentRe.FindStringSubmatch(line); match != nil && inAmendments {
			record.amendments = append(record.amendments, amendment{date: match[1], text: match[2]})
			hasOptions = hasOptions || strings.HasPrefix(match[2], "Options considered")
		}
	}
	switch {
	case record.num == "":
		return adr{}, errors.New("no `# ADR-NNNN: title` line")
	case !strings.HasPrefix(file, record.num+"-"):
		return adr{}, fmt.Errorf("title says ADR-%s but the file name doesn't", record.num)
	case record.status == "":
		return adr{}, errors.New("no `- **Status:**` line")
	case record.date == "":
		return adr{}, errors.New("no `- **Date:** YYYY-MM-DD` line")
	case !hasOptions:
		return adr{}, errors.New("no `## Options considered` section")
	}
	return record, nil
}

// event is one row of the timeline: an ADR accepted or amended on a date.
type event struct {
	date, num string
	accepted  bool
	text      string
}

// render builds the page. ADR numbers in a status line become links, and one naming a missing ADR is an error.
func render(adrs []adr) (string, error) {
	files := make(map[string]string, len(adrs))
	for _, record := range adrs {
		files[record.num] = record.file
	}
	link := func(num string) string { return fmt.Sprintf("[ADR-%s](%s)", num, files[num]) }

	var builder strings.Builder
	builder.WriteString("<!-- Generated by tools/adrtimeline from the ADR files. Don't edit: run `task docs:timeline`. -->\n")
	builder.WriteString("# Decision timeline\n\n")
	builder.WriteString("Every decision and amendment, generated from each ADR's header and its `## Amendments` section. ")
	builder.WriteString("An accepted decision is never rewritten: a new ADR amends or supersedes it, and the old one's ")
	builder.WriteString("status points to the new one.\n\n")
	builder.WriteString("## Decisions\n\n| ADR | Decided | Status |\n|---|---|---|\n")

	var events []event
	for _, record := range adrs {
		var missing string
		status := adrRefRe.ReplaceAllStringFunc(record.status, func(ref string) string {
			num := ref[len("ADR-"):]
			if _, ok := files[num]; !ok {
				missing = ref
				return ref
			}
			return link(num)
		})
		if missing != "" {
			return "", fmt.Errorf("%s: status names %s, which has no file", record.file, missing)
		}
		fmt.Fprintf(&builder, "| [ADR-%s: %s](%s) | %s | %s |\n", record.num, cell(record.title), record.file, record.date, cell(status))
		events = append(events, event{date: record.date, num: record.num, accepted: true, text: record.title})
		for _, amendment := range record.amendments {
			events = append(events, event{date: amendment.date, num: record.num, text: amendment.text})
		}
	}

	// Newest first; on one day, acceptances before amendments, then by ADR number. Stable keeps an ADR's own
	// amendments in the order it lists them.
	sort.SliceStable(events, func(i int, j int) bool {
		first, second := events[i], events[j]
		if first.date != second.date {
			return first.date > second.date
		}
		if first.accepted != second.accepted {
			return first.accepted
		}
		return first.num < second.num
	})

	builder.WriteString("\n## Timeline\n")
	day := ""
	for _, event := range events {
		if event.date != day {
			day = event.date
			fmt.Fprintf(&builder, "\n### %s\n\n", day)
		}
		verb := "amended"
		if event.accepted {
			verb = "accepted"
		}
		fmt.Fprintf(&builder, "- **%s %s:** %s\n", link(event.num), verb, event.text)
	}
	return builder.String(), nil
}

// cell escapes a value for a Markdown table cell.
func cell(text string) string { return strings.ReplaceAll(text, "|", `\|`) }
