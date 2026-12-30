package main

import (
	"strings"
	"testing"
)

func TestLoadEntriesNoErrors(t *testing.T) {
	entries, err := loadEntries()
	if err != nil {
		t.Fatalf("loadEntries() failed: %v", err)
	}
	if len(entries) == 0 {
		t.Fatal("loadEntries() returned zero entries")
	}
}

func TestEveryEntryResolvesBySlug(t *testing.T) {
	entries, err := loadEntries()
	if err != nil {
		t.Fatalf("loadEntries() failed: %v", err)
	}
	for _, e := range entries {
		if find(entries, normalize(e.slug)) == nil {
			t.Errorf("entry %q does not resolve by its own slug", e.slug)
		}
	}
}

func TestNoDuplicateAliasesAcrossEntries(t *testing.T) {
	entries, err := loadEntries()
	if err != nil {
		t.Fatalf("loadEntries() failed: %v", err)
	}

	owner := map[string]string{}
	for _, e := range entries {
		candidates := append([]string{e.slug, e.title}, e.aliases...)
		for _, c := range candidates {
			key := normalize(c)
			if key == "" {
				continue
			}
			id := e.pack + "/" + e.slug
			if prev, exists := owner[key]; exists && prev != id {
				t.Errorf("alias %q is claimed by both %q and %q, they'll silently shadow each other", key, prev, id)
			}
			owner[key] = id
		}
	}
}

func TestEveryEntryHasAPack(t *testing.T) {
	entries, err := loadEntries()
	if err != nil {
		t.Fatalf("loadEntries() failed: %v", err)
	}
	for _, e := range entries {
		if e.pack == "" {
			t.Errorf("entry %q has no pack, it won't be reachable via 'kube-why list <pack>'", e.slug)
		}
	}
}

func TestAtLeastTwoPacksExist(t *testing.T) {
	entries, err := loadEntries()
	if err != nil {
		t.Fatalf("loadEntries() failed: %v", err)
	}
	packs := packNames(entries)
	if len(packs) < 2 {
		t.Fatalf("expected at least 2 packs (kubernetes + one more), got %v", packs)
	}
}

func TestEveryEntryHasRequiredFields(t *testing.T) {
	entries, err := loadEntries()
	if err != nil {
		t.Fatalf("loadEntries() failed: %v", err)
	}
	for _, e := range entries {
		if e.title == "" {
			t.Errorf("entry %q has no title", e.slug)
		}
		if e.category == "" {
			t.Errorf("entry %q has no category", e.slug)
		}
		if len(e.aliases) == 0 {
			t.Errorf("entry %q has no aliases, it can only be found by its exact slug", e.slug)
		}
		if e.body == "" {
			t.Errorf("entry %q has an empty body", e.slug)
		}
	}
}

func TestNormalize(t *testing.T) {
	cases := map[string]string{
		"CrashLoopBackOff":     "crashloopbackoff",
		"crash-loop-backoff":   "crashloopbackoff",
		" image pull backoff ": "imagepullbackoff",
		"OOM_Killed":           "oomkilled",
	}
	for in, want := range cases {
		if got := normalize(in); got != want {
			t.Errorf("normalize(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestFindMatchesByAliasCaseAndSpacing(t *testing.T) {
	entries, err := loadEntries()
	if err != nil {
		t.Fatalf("loadEntries() failed: %v", err)
	}

	e := find(entries, normalize("OOMKilled"))
	if e == nil {
		t.Fatal("expected a match for OOMKilled")
	}
	if e.slug != "oomkilled" {
		t.Errorf("normalize/find resolved to slug %q, want %q", e.slug, "oomkilled")
	}

	if find(entries, normalize("not-a-real-error-xyz")) != nil {
		t.Error("expected no match for a nonsense term")
	}
}

func TestParseEntryRejectsMissingFrontmatter(t *testing.T) {
	_, err := parseEntry("broken", "# Just a heading\nno frontmatter here")
	if err == nil {
		t.Fatal("expected an error for a file with no frontmatter block")
	}
}

func TestParseEntryRejectsMissingTitle(t *testing.T) {
	raw := "---\naliases: [foo]\ncategory: pod\n---\n# Body\n"
	_, err := parseEntry("broken", raw)
	if err == nil {
		t.Fatal("expected an error for a frontmatter block with no title")
	}
}

func TestRelatedEntriesResolve(t *testing.T) {
	entries, err := loadEntries()
	if err != nil {
		t.Fatalf("loadEntries() failed: %v", err)
	}

	for _, e := range entries {
		idx := strings.Index(e.body, "## Related")
		if idx == -1 {
			t.Errorf("entry %q has no Related section", e.slug)
			continue
		}
		lines := strings.Split(e.body[idx:], "\n")
		for _, line := range lines[1:] {
			line = strings.TrimSpace(line)
			if line == "" {
				continue
			}
			if !strings.HasPrefix(line, "-") {
				break
			}
			name := strings.TrimSpace(strings.TrimPrefix(line, "-"))
			if find(entries, normalize(name)) == nil {
				t.Errorf("%s/%s: Related entry %q doesn't resolve, it'll look like a dead reference to anyone who types it", e.pack, e.slug, name)
			}
		}
	}
}

func TestLintFileValidYAML(t *testing.T) {
	docs := lintFile([]byte("a: 1\nb: 2\n"))
	if len(docs) != 1 || !docs[0].Valid {
		t.Fatalf("lintFile() = %+v, want one valid document", docs)
	}
}

func TestLintFileInvalidYAML(t *testing.T) {
	docs := lintFile([]byte("a: 1\n\tb: 2\n"))
	if len(docs) != 1 || docs[0].Valid || docs[0].Error == "" {
		t.Fatalf("lintFile() = %+v, want one invalid document with an error message", docs)
	}
}

func TestLintFileMultiDocument(t *testing.T) {
	docs := lintFile([]byte("a: 1\n---\nb: 2\n---\n"))
	if len(docs) != 2 {
		t.Fatalf("lintFile() returned %d documents, want 2 (trailing empty doc shouldn't count)", len(docs))
	}
	for _, d := range docs {
		if !d.Valid {
			t.Errorf("document %d: expected valid, got error %q", d.Index, d.Error)
		}
	}
}

func TestParseSectionsSplitsOnHeadings(t *testing.T) {
	body := "# Title\nintro line, dropped\n## What it means\nline one\nline two\n## Fix it\nfix line\n"
	sections := parseSections(body)
	if len(sections) != 2 {
		t.Fatalf("parseSections() returned %d sections, want 2", len(sections))
	}
	if sections[0].Heading != "What it means" || sections[0].Body != "line one\nline two" {
		t.Errorf("section[0] = %+v", sections[0])
	}
	if sections[1].Heading != "Fix it" || sections[1].Body != "fix line" {
		t.Errorf("section[1] = %+v", sections[1])
	}
}

func TestListCompletion(t *testing.T) {
	entries := []entry{
		{pack: "helm", slug: "first"},
		{pack: "docker", slug: "second"},
		{pack: "helm", slug: "third"},
	}
	if got := strings.Join(candidateNames(entries, "list"), ","); got != "docker,helm" {
		t.Errorf("list candidates = %q, want docker,helm", got)
	}
	if got := candidateNames(entries, "list", "helm"); len(got) != 0 {
		t.Errorf("unexpected candidates after a pack: %v", got)
	}
}

func TestCandidateNamesCoversEverySlugAndSubcommand(t *testing.T) {
	entries, err := loadEntries()
	if err != nil {
		t.Fatalf("loadEntries() failed: %v", err)
	}
	names := candidateNames(entries)
	seen := map[string]bool{}
	for _, n := range names {
		seen[n] = true
	}
	for _, sub := range subcommands {
		if !seen[sub] {
			t.Errorf("candidateNames() is missing subcommand %q", sub)
		}
	}
	for _, e := range entries {
		if !seen[e.slug] {
			t.Errorf("candidateNames() is missing entry slug %q", e.slug)
		}
	}
}

// TestSuggestIgnoresCoincidentalSubstring is a regression test: normalize()
// strips spaces, so a naive Contains check on the fully-smashed-together
// title let "ooml" (prefix "oom") suggest "too many open files", purely
// because "oom" happens to appear at the seam between "too" and "many"
// once the space is gone, nothing to do with OOM.
func TestSuggestIgnoresCoincidentalSubstring(t *testing.T) {
	entries, err := loadEntries()
	if err != nil {
		t.Fatalf("loadEntries() failed: %v", err)
	}
	for _, title := range suggest(entries, "ooml") {
		if strings.Contains(strings.ToLower(title), "too many") {
			t.Errorf("suggest(%q) wrongly included %q via a coincidental substring match", "ooml", title)
		}
	}
}

func TestSuggestMatchesRealWordPrefix(t *testing.T) {
	entries, err := loadEntries()
	if err != nil {
		t.Fatalf("loadEntries() failed: %v", err)
	}
	found := false
	for _, title := range suggest(entries, "ooml") {
		if title == "OOMKilled" {
			found = true
		}
	}
	if !found {
		t.Errorf("suggest(%q) should still include %q, a genuine word-prefix match", "ooml", "OOMKilled")
	}
}

func TestParseEntryParsesAliasesList(t *testing.T) {
	raw := "---\ntitle: Example\naliases: [one, two, three]\ncategory: pod\n---\nbody text\n"
	e, err := parseEntry("example", raw)
	if err != nil {
		t.Fatalf("parseEntry failed: %v", err)
	}
	want := []string{"one", "two", "three"}
	if len(e.aliases) != len(want) {
		t.Fatalf("got %d aliases, want %d", len(e.aliases), len(want))
	}
	for i, a := range want {
		if e.aliases[i] != a {
			t.Errorf("alias[%d] = %q, want %q", i, e.aliases[i], a)
		}
	}
}
