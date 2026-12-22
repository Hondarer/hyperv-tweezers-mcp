package doclinks

import (
	"bufio"
	"fmt"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"reflect"
	"regexp"
	"sort"
	"strings"
	"testing"
	"unicode"
)

// link is one inline link or image found outside code.
type link struct {
	line   int
	text   string
	target string
}

// doc is what the check needs from one Markdown file.
type doc struct {
	links    []link
	anchors  map[string]bool
	problems []problem // syntax the check does not support, or an unclosed fence
}

type problem struct {
	line int
	msg  string
}

var (
	atxHeading   = regexp.MustCompile(`^ {0,3}(#{1,6})(?:[ \t]+(.*))?$`)
	closingHash  = regexp.MustCompile(`[ \t]+#+[ \t]*$`)
	onlyHashes   = regexp.MustCompile(`^#+$`)
	refDef       = regexp.MustCompile(`^ {0,3}\[[^\]]+\]:[ \t]*\S`)
	htmlAnchor   = regexp.MustCompile(`(?i)<a\s[^>]*href\s*=`)
	schemePrefix = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9+.-]*:`)
)

// parse reads a Markdown file: front matter, HTML comments and fenced code blocks are skipped; code
// spans are skipped inside a line. Headings give anchors with GitHub's rule.
func parse(content string) doc {
	d := doc{anchors: map[string]bool{}}
	seen := map[string]int{}
	sc := bufio.NewScanner(strings.NewReader(content))
	sc.Buffer(make([]byte, 1024*1024), 1024*1024)
	n := 0
	inFront := false
	inComment := false
	fence := ""
	fenceLine := 0
	for sc.Scan() {
		n++
		line := strings.TrimSuffix(sc.Text(), "\r")
		if n == 1 && line == "---" {
			inFront = true
			continue
		}
		if inFront {
			if line == "---" {
				inFront = false
			}
			continue
		}
		if fence != "" {
			t := strings.TrimSpace(line)
			if strings.HasPrefix(t, fence) && strings.Trim(t, fence[:1]) == "" {
				fence = ""
			}
			continue
		}
		if inComment {
			i := strings.Index(line, "-->")
			if i < 0 {
				continue
			}
			inComment = false
			line = line[i+3:]
		}
		// HTML comments that start on this line (one or more, possibly left open).
		for {
			i := strings.Index(line, "<!--")
			if i < 0 {
				break
			}
			j := strings.Index(line[i+4:], "-->")
			if j < 0 {
				line = line[:i]
				inComment = true
				break
			}
			line = line[:i] + line[i+4+j+3:]
		}
		if f := fenceOpen(line); f != "" {
			fence = f
			fenceLine = n
			continue
		}
		if m := atxHeading.FindStringSubmatch(line); m != nil {
			text := strings.TrimSpace(closingHash.ReplaceAllString(" "+m[2], ""))
			if onlyHashes.MatchString(text) {
				text = ""
			}
			if strings.Contains(text, "](") || strings.Contains(text, "<") {
				d.problems = append(d.problems, problem{n, "unsupported heading markup"})
			}
			// Duplicates get -1, -2, ... as github-slugger numbers them.
			base := Slug(text)
			a := base
			for {
				if _, ok := seen[a]; !ok {
					break
				}
				seen[base]++
				a = fmt.Sprintf("%s-%d", base, seen[base])
			}
			seen[a] = 0
			d.anchors[a] = true
		}
		plain := stripCodeSpans(line)
		if refDef.MatchString(plain) || htmlAnchor.MatchString(plain) {
			d.problems = append(d.problems, problem{n, "unsupported link syntax"})
		}
		for _, l := range extractLinks(line) {
			l.line = n
			d.links = append(d.links, l)
		}
	}
	if fence != "" {
		d.problems = append(d.problems, problem{fenceLine, "unclosed code fence"})
	}
	return d
}

// fenceOpen returns the fence string (``` or ~~~ of the opening length) when the line opens a fenced
// code block. Leading spaces of any width are allowed, since fences appear inside list items.
func fenceOpen(line string) string {
	t := strings.TrimLeft(line, " \t")
	for _, c := range []string{"`", "~"} {
		k := 0
		for k < len(t) && t[k] == c[0] {
			k++
		}
		if k >= 3 {
			if c == "`" && strings.Contains(t[k:], "`") {
				return ""
			}
			return t[:k]
		}
	}
	return ""
}

// stripCodeSpans removes code spans (N backticks up to the next run of exactly N backticks) and
// replaces backslash-escaped characters, so that link syntax inside them is not seen.
func stripCodeSpans(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); {
		if s[i] == '\\' && i+1 < len(s) {
			b.WriteString("  ")
			i += 2
			continue
		}
		if s[i] == '`' {
			k := i
			for k < len(s) && s[k] == '`' {
				k++
			}
			run := k - i
			end := -1
			for j := k; j < len(s); {
				if s[j] != '`' {
					j++
					continue
				}
				m := j
				for m < len(s) && s[m] == '`' {
					m++
				}
				if m-j == run {
					end = m
					break
				}
				j = m
			}
			if end < 0 {
				b.WriteString(s[i:k])
				i = k
				continue
			}
			b.WriteString(strings.Repeat(" ", end-i))
			i = end
			continue
		}
		b.WriteByte(s[i])
		i++
	}
	return b.String()
}

// extractLinks finds [text](target) and ![alt](target) outside code spans.
func extractLinks(line string) []link {
	plain := stripCodeSpans(line)
	var out []link
	for i := 0; i < len(plain); i++ {
		if plain[i] != '[' {
			continue
		}
		// Find the matching ] with nesting.
		depth := 0
		j := i
		for ; j < len(plain); j++ {
			if plain[j] == '[' {
				depth++
			} else if plain[j] == ']' {
				depth--
				if depth == 0 {
					break
				}
			}
		}
		if j >= len(plain)-1 || plain[j+1] != '(' {
			continue
		}
		k := j + 2
		var target string
		end := -1
		if k < len(plain) && plain[k] == '<' {
			e := strings.IndexByte(plain[k:], '>')
			if e < 0 {
				continue
			}
			target = plain[k+1 : k+e]
			k += e + 1
		} else {
			p := 0
			s := k
			for ; k < len(plain); k++ {
				c := plain[k]
				if c == ' ' || c == '\t' {
					break
				}
				if c == '(' {
					p++
				} else if c == ')' {
					if p == 0 {
						break
					}
					p--
				}
			}
			target = plain[s:k]
		}
		// Optional title, then ).
		rest := plain[k:]
		trim := strings.TrimLeft(rest, " \t")
		if strings.HasPrefix(trim, ")") {
			end = k + (len(rest) - len(trim)) + 1
		} else if len(trim) > 0 && len(trim) < len(rest) && strings.ContainsRune(`"'(`, rune(trim[0])) {
			closer := map[byte]byte{'"': '"', '\'': '\'', '(': ')'}[trim[0]]
			e := strings.IndexByte(trim[1:], closer)
			if e >= 0 && strings.HasPrefix(strings.TrimLeft(trim[e+2:], " \t"), ")") {
				after := strings.TrimLeft(trim[e+2:], " \t")
				end = len(plain) - len(after) + 1
			}
		}
		if end < 0 {
			continue
		}
		out = append(out, link{text: line[i+1 : j], target: target})
		i = end - 1
	}
	return out
}

// Slug returns the GitHub anchor of a heading text (without the user-content- prefix and without the
// number added to duplicates).
func Slug(text string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(text) {
		switch {
		case r == '-' || r == '_':
			b.WriteRune(r)
		case r == ' ':
			b.WriteRune('-')
		case unicode.IsLetter(r) || unicode.Is(unicode.M, r) || unicode.Is(unicode.Nd, r) || unicode.Is(unicode.Nl, r) || unicode.Is(unicode.Pc, r):
			b.WriteRune(r)
		}
	}
	return b.String()
}

// canonicalDoc reports whether rel is a source-of-truth document. A relative link from one of these
// documents to docs/prompts/ fails the check. rel uses forward slashes.
func canonicalDoc(rel string) bool {
	switch rel {
	case "README.md", "docs/README.md":
		return true
	}
	if (strings.HasPrefix(rel, "docs/ja/") || strings.HasPrefix(rel, "docs/en/")) && strings.HasSuffix(rel, ".md") {
		return true
	}
	const prefix = ".agents/skills/"
	if strings.HasPrefix(rel, prefix) {
		name, ok := strings.CutSuffix(strings.TrimPrefix(rel, prefix), "/SKILL.md")
		return ok && name != "" && !strings.Contains(name, "/")
	}
	return false
}

// promptsTarget reports whether rel, a repository-relative path, is docs/prompts or something inside
// it. The path is cleaned first, so a target that steps out of docs/prompts with .. is not a match.
func promptsTarget(rel string) bool {
	rel = path.Clean(rel)
	return rel == "docs/prompts" || strings.HasPrefix(rel, "docs/prompts/")
}

// archived lists what scripts/release.ps1 packs besides the executables and the licenses.
var archived = []string{"README.md", "LICENSE", "SECURITY.md", "docs/README.md", "docs/ja", "docs/en"}

// inArchive reports whether rel, a repository-relative path, is in the release archive. The links of a
// document in the archive must work there too.
func inArchive(rel string) bool {
	rel = path.Clean(rel)
	for _, a := range archived {
		if rel == a || strings.HasPrefix(rel, a+"/") {
			return true
		}
	}
	return rel == "docs"
}

// repoRoot returns the repository root, two levels above this package.
func repoRoot(t *testing.T) string {
	t.Helper()
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(filepath.Join(root, "go.mod"))
	if err != nil || !strings.Contains(string(b), "module github.com/hondarer/hyperv-tweezers-mcp") {
		t.Fatalf("repository root not found at %s", root)
	}
	return root
}

// documents lists the checked files as slash-separated paths relative to root.
func documents(t *testing.T, root string) []string {
	t.Helper()
	var out []string
	for _, f := range []string{"README.md", "AGENTS.md", "SECURITY.md"} {
		if _, err := os.Stat(filepath.Join(root, f)); err == nil {
			out = append(out, f)
		}
	}
	err := filepath.WalkDir(filepath.Join(root, "docs"), func(p string, e os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !e.IsDir() && strings.HasSuffix(e.Name(), ".md") {
			r, _ := filepath.Rel(root, p)
			out = append(out, filepath.ToSlash(r))
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	skills, _ := filepath.Glob(filepath.Join(root, ".agents", "skills", "*", "SKILL.md"))
	for _, s := range skills {
		r, _ := filepath.Rel(root, s)
		out = append(out, filepath.ToSlash(r))
	}
	sort.Strings(out)
	return out
}

// exists reports whether the slash path rel (relative to root) exists with exactly this case in every
// element; real is the actual name of the first element that differs only in case.
func exists(root, rel string) (ok bool, isDir bool, real string) {
	dir := root
	parts := strings.Split(rel, "/")
	for i, p := range parts {
		if p == "" || p == "." {
			continue
		}
		entries, err := os.ReadDir(dir)
		if err != nil {
			return false, false, ""
		}
		found := false
		for _, e := range entries {
			if e.Name() == p {
				found = true
				isDir = e.IsDir()
				break
			}
			if strings.EqualFold(e.Name(), p) {
				real = e.Name()
			}
		}
		if !found {
			return false, false, real
		}
		dir = filepath.Join(dir, p)
		_ = i
	}
	return true, isDir, ""
}

// brokenLinks checks every document under root. The returned lines use the failure format
// path:line: [text](target): reason.
func brokenLinks(t *testing.T, root string) (nFiles int, fails []string) {
	t.Helper()
	files := documents(t, root)
	if len(files) == 0 {
		t.Fatal("no documents found")
	}
	cache := map[string]doc{}
	load := func(rel string) doc {
		if d, ok := cache[rel]; ok {
			return d
		}
		b, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
		if err != nil {
			t.Fatal(err)
		}
		d := parse(string(b))
		cache[rel] = d
		return d
	}
	add := func(file string, l link, why string) {
		fails = append(fails, fmt.Sprintf("%s:%d: [%s](%s): %s", file, l.line, l.text, l.target, why))
	}
	for _, f := range files {
		d := load(f)
		for _, p := range d.problems {
			fails = append(fails, fmt.Sprintf("%s:%d: %s", f, p.line, p.msg))
		}
		for _, l := range d.links {
			target := l.target
			if target == "" {
				add(f, l, "empty link")
				continue
			}
			if schemePrefix.MatchString(target) || strings.HasPrefix(target, "//") {
				continue
			}
			pth, frag, _ := strings.Cut(target, "#")
			if frag != "" {
				if u, err := url.PathUnescape(frag); err == nil {
					frag = u
				}
			}
			if pth == "" {
				if !d.anchors[frag] {
					add(f, l, "no heading for #"+frag)
				}
				continue
			}
			if u, err := url.PathUnescape(pth); err == nil {
				pth = u
			}
			var rel string
			if strings.HasPrefix(pth, "/") {
				rel = path.Clean(strings.TrimPrefix(pth, "/"))
			} else {
				rel = path.Clean(path.Join(path.Dir(f), pth))
			}
			if rel == ".." || strings.HasPrefix(rel, "../") {
				add(f, l, "outside the repository")
				continue
			}
			if canonicalDoc(f) && promptsTarget(rel) {
				add(f, l, "link to docs/prompts/")
				continue
			}
			if inArchive(f) && !inArchive(rel) {
				add(f, l, "not in the release archive; write the path as code or link to GitHub")
				continue
			}
			ok, isDir, real := exists(root, rel)
			if !ok {
				if real != "" {
					add(f, l, "no such file (case differs: "+real+")")
				} else {
					add(f, l, "no such file")
				}
				continue
			}
			if frag == "" {
				continue
			}
			if isDir {
				add(f, l, "anchor on a directory")
				continue
			}
			if strings.HasSuffix(rel, ".md") && !load(rel).anchors[frag] {
				add(f, l, "no heading for #"+frag)
			}
		}
	}
	return len(files), fails
}

func TestRepositoryLinks(t *testing.T) {
	root := repoRoot(t)
	n, fails := brokenLinks(t, root)
	for _, s := range fails {
		t.Error(s)
	}
	if len(fails) > 0 {
		t.Errorf("%d broken links in %d documents", len(fails), n)
	}
}

func TestCanonicalDoc(t *testing.T) {
	for _, c := range []struct {
		rel  string
		want bool
	}{
		{"README.md", true},
		{"docs/README.md", true},
		{"docs/ja/development.md", true},
		{"docs/en/development.md", true},
		{"docs/ja/sub/a.md", true},
		{".agents/skills/tweezers-connect/SKILL.md", true},
		{"AGENTS.md", false},
		{"docs/prompts/past/README.md", false},
		{"docs/prompts/current/x.md", false},
		{".agents/skills/SKILL.md", false},
		{".agents/skills/a/b/SKILL.md", false},
		{"docs/ja", false},
		{"docs/ja/file.txt", false},
		{"docs/other/a.md", false},
	} {
		if got := canonicalDoc(c.rel); got != c.want {
			t.Errorf("canonicalDoc(%q) = %v, want %v", c.rel, got, c.want)
		}
	}
}

func TestPromptsTarget(t *testing.T) {
	for _, c := range []struct {
		rel  string
		want bool
	}{
		{"docs/prompts", true},
		{"docs/prompts/", true},
		{"docs/prompts/past/x.md", true},
		{"docs/ja/../prompts/past/x.md", true},
		{"docs/prompts/../ja/x.md", false},
		{"docs/prompts.md", false},
		{"docs/prompts-extra/x.md", false},
		{"docs/prompt/x.md", false},
		{"README.md", false},
		{"", false},
	} {
		if got := promptsTarget(c.rel); got != c.want {
			t.Errorf("promptsTarget(%q) = %v, want %v", c.rel, got, c.want)
		}
	}
}

func TestPromptsLinksFailOnlyFromCanonicalDocs(t *testing.T) {
	root := t.TempDir()
	files := map[string]string{
		".agents/skills/demo/SKILL.md": "" +
			"---\n" +
			"name: demo\n" +
			"see: [hidden](../../../docs/prompts/past/x.md)\n" +
			"---\n" +
			"\n" +
			"# Demo\n" +
			"\n" +
			"[record](../../../docs/prompts/past/x.md)\n",
		"AGENTS.md": "" +
			"# Agents\n" +
			"\n" +
			"[record](docs/prompts/past/x.md#x)\n",
		"README.md": "" +
			"# Readme\n" +
			"\n" +
			"[past](docs/prompts/past/x.md)\n" +
			"\n" +
			"[web](https://example.com/docs/prompts/x.md)\n" +
			"\n" +
			"[proto](//example.com/docs/prompts/x.md)\n",
		"docs/README.md": "" +
			"# Docs\n" +
			"\n" +
			"[ja](ja/a.md)\n" +
			"\n" +
			"[abs](/docs/prompts/past/x.md)\n" +
			"\n" +
			"[dir](prompts/)\n",
		"docs/en/b.md": "" +
			"# B\n" +
			"\n" +
			"[missing](../prompts/no-such.md)\n" +
			"\n" +
			"[self](#b)\n",
		"docs/ja/a.md": "" +
			"# A\n" +
			"\n" +
			"See [record](../prompts/past/x.md) and [en](../en/b.md).\n" +
			"\n" +
			"![shot](../prompts/past/x.md)\n" +
			"\n" +
			"[dir](../prompts/)\n" +
			"\n" +
			"Code `../prompts/past/x.md` and [out](../prompts/../en/b.md).\n" +
			"\n" +
			"[enc](../prompts%2Fpast/x.md)\n" +
			"\n" +
			"<!-- [hidden](../prompts/past/x.md) -->\n",
		"docs/prompts/past/x.md": "" +
			"# X\n" +
			"\n" +
			"[ja](../../ja/a.md)\n" +
			"\n" +
			"[sib](y.md)\n",
		"docs/prompts/past/y.md": "# Y\n",
	}
	for rel, content := range files {
		p := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	_, fails := brokenLinks(t, root)
	want := []string{
		".agents/skills/demo/SKILL.md:8: [record](../../../docs/prompts/past/x.md): link to docs/prompts/",
		"README.md:3: [past](docs/prompts/past/x.md): link to docs/prompts/",
		"docs/README.md:5: [abs](/docs/prompts/past/x.md): link to docs/prompts/",
		"docs/README.md:7: [dir](prompts/): link to docs/prompts/",
		"docs/en/b.md:3: [missing](../prompts/no-such.md): link to docs/prompts/",
		"docs/ja/a.md:3: [record](../prompts/past/x.md): link to docs/prompts/",
		"docs/ja/a.md:5: [shot](../prompts/past/x.md): link to docs/prompts/",
		"docs/ja/a.md:7: [dir](../prompts/): link to docs/prompts/",
		"docs/ja/a.md:11: [enc](../prompts%2Fpast/x.md): link to docs/prompts/",
	}
	if !reflect.DeepEqual(fails, want) {
		t.Errorf("fails =\n%s\nwant\n%s", strings.Join(fails, "\n"), strings.Join(want, "\n"))
	}
}

func TestArchiveLinks(t *testing.T) {
	root := t.TempDir()
	for rel, content := range map[string]string{
		"README.md":      "[a](docs/ja/a.md) [b](docs/) [c](LICENSE) [d](AGENTS.md)\n",
		"LICENSE":        "",
		"AGENTS.md":      "[a](scripts/x.ps1)\n",
		"docs/ja/a.md":   "[a](../README.md) [b](../../scripts/x.ps1)\n",
		"docs/README.md": "",
		"scripts/x.ps1":  "",
	} {
		p := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	_, fails := brokenLinks(t, root)
	const why = ": not in the release archive; write the path as code or link to GitHub"
	want := []string{"README.md:1: [d](AGENTS.md)" + why, "docs/ja/a.md:1: [b](../../scripts/x.ps1)" + why}
	if !reflect.DeepEqual(fails, want) {
		t.Errorf("fails = %q, want %q", fails, want)
	}
}

// TestArchiveList checks that the release script packs what inArchive assumes.
func TestArchiveList(t *testing.T) {
	b, err := os.ReadFile(filepath.Join(repoRoot(t), "scripts", "release.ps1"))
	if err != nil {
		t.Fatal(err)
	}
	for _, a := range archived {
		if !strings.Contains(string(b), "'"+a+"'") {
			t.Errorf("scripts/release.ps1 does not name '%s'", a)
		}
	}
}
