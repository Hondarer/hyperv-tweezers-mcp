package main

import (
	"flag"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/hondarer/hyperv-tweezers-mcp/internal/cli"
	"github.com/hondarer/hyperv-tweezers-mcp/internal/tools"
)

// tools.md holds the list of tools and reference.md the options. These tests compare them with the code, and
// check that the other documents and the help use only names that exist.

const root = "../.."

func readDoc(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(root, path))
	if err != nil {
		t.Fatal(err)
	}
	return strings.ReplaceAll(string(b), "\r\n", "\n")
}

func toolNames(t *testing.T) []string {
	t.Helper()
	ct, st := mcp.NewInMemoryTransports()
	if _, err := tools.NewServer(tools.Deps{}).Connect(t.Context(), st, nil); err != nil {
		t.Fatal(err)
	}
	cs, err := mcp.NewClient(&mcp.Implementation{Name: "test"}, nil).Connect(t.Context(), ct, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer cs.Close()
	list, err := cs.ListTools(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, tool := range list.Tools {
		names = append(names, tool.Name)
	}
	return names
}

func flagNames(fs *flag.FlagSet) []string {
	var names []string
	fs.VisitAll(func(f *flag.Flag) { names = append(names, "--"+f.Name) })
	return names
}

func optionNames() []string {
	_, fs, _ := parse(nil)
	return flagNames(fs)
}

// commandOptions returns the options of the commands. Most are those of the server.
func commandOptions() []string {
	_, _, _, register, _ := parseRegister(nil)
	_, _, start := startFlags()
	// The options of "credential set" are parsed where they are used.
	return slices.Concat(flagNames(register), flagNames(start), cli.OptionNames(), []string{"--user", "--password-stdin"})
}

// firstCells returns the first name in backticks of each row of the tables between heading and the next
// heading of the same or a higher level.
func firstCells(t *testing.T, file, text, heading string) []string {
	t.Helper()
	_, section, ok := strings.Cut(text, "\n"+heading+"\n")
	if !ok {
		t.Fatalf("%s has no heading %q", file, heading)
	}
	level := strings.Count(strings.SplitN(heading, " ", 2)[0], "#")
	if i := regexp.MustCompile(`(?m)^#{1,` + string(rune('0'+level)) + `} `).FindStringIndex(section); i != nil {
		section = section[:i[0]]
	}
	var names []string
	for _, m := range regexp.MustCompile("(?m)^\\| `([^` ]+)[^`]*` \\|").FindAllStringSubmatch(section, -1) {
		names = append(names, m[1])
	}
	return names
}

func compare(t *testing.T, what string, got, want []string) {
	t.Helper()
	got, want = slices.Sorted(slices.Values(got)), slices.Sorted(slices.Values(want))
	if !slices.Equal(got, want) {
		t.Errorf("%s:\n  document %v\n  code     %v", what, got, want)
	}
}

func TestReference(t *testing.T) {
	for _, l := range []struct{ dir, tools, options string }{
		{"ja", "## ツール一覧", "### オプション"},
		{"en", "## Tool list", "### Options"},
	} {
		file := "docs/" + l.dir + "/tools.md"
		text := readDoc(t, file)
		compare(t, file, firstCells(t, file, text, l.tools), toolNames(t))
		for _, name := range toolNames(t) {
			if strings.Count(text, "\n### "+name+"\n") != 1 {
				t.Errorf("%s does not describe %s under a heading of its own", file, name)
			}
		}
		file = "docs/" + l.dir + "/reference.md"
		text = readDoc(t, file)
		compare(t, file, firstCells(t, file, text, l.options), optionNames())
		for _, name := range commandOptions() {
			if !strings.Contains(text, "| `"+name) {
				t.Errorf("%s does not describe %s in a table", file, name)
			}
		}
	}
}

func TestDocumentsUseExistingNames(t *testing.T) {
	files := []string{"README.md", "SECURITY.md", "docs/README.md"}
	for _, pattern := range []string{"docs/ja/*.md", "docs/en/*.md", ".agents/skills/*/SKILL.md", "internal/tools/help/*.md"} {
		found, err := filepath.Glob(filepath.Join(root, pattern))
		if err != nil || len(found) == 0 {
			t.Fatalf("no file matches %s (%v)", pattern, err)
		}
		for _, f := range found {
			rel, _ := filepath.Rel(root, f)
			files = append(files, rel)
		}
	}
	names := slices.Concat(toolNames(t), optionNames(), commandOptions(), []string{"--help", "--version"})
	mention := regexp.MustCompile("`(?:tweezers )?((?:vm|tweezers)_[a-z_]+|--[a-z][a-z-]*)[^`]*`")
	for _, file := range files {
		for i, line := range strings.Split(readDoc(t, file), "\n") {
			for _, m := range mention.FindAllStringSubmatch(line, -1) {
				if m[1] != "vm_id" && m[1] != "--allow-" && !slices.Contains(names, m[1]) {
					t.Errorf("%s:%d: %s does not exist", file, i+1, m[1])
				}
			}
		}
	}
	for _, file := range []string{"README.md", "internal/tools/help/overview.md"} {
		text := readDoc(t, file)
		for _, name := range toolNames(t) {
			if !strings.Contains(text, "`"+name+"`") {
				t.Errorf("%s does not name %s", file, name)
			}
		}
	}
}
