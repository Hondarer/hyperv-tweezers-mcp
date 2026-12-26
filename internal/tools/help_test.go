package tools

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/hondarer/hyperv-tweezers-mcp/internal/audit"
	"github.com/hondarer/hyperv-tweezers-mcp/internal/policy"
)

// maxHelp keeps a topic short enough to be read with one call, in bytes.
const maxHelp = 19300

func TestHelpTopics(t *testing.T) {
	files, err := helpFS.ReadDir("help")
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != len(helpTopics) {
		t.Errorf("%d files in help/ for %d topics", len(files), len(helpTopics))
	}
	cs := connect(t, Deps{Worker: &fake{}, Policy: policy.Policy{AllowVMs: []string{"secret-vm"}, AllowPower: policy.Actions{All: true}}})
	list, err := cs.ListResources(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(list.Resources) != len(helpTopics) {
		t.Errorf("%d resources for %d topics", len(list.Resources), len(helpTopics))
	}
	for _, topic := range helpTopics {
		res, text := call(t, cs, "tweezers_help", map[string]any{"topic": topic})
		if res.IsError || !strings.HasPrefix(text, "# ") || !strings.HasSuffix(text, "\n") {
			t.Errorf("%s: %.200s", topic, text)
		}
		if len(text) > maxHelp {
			t.Errorf("%s has %d bytes, more than %d", topic, len(text), maxHelp)
		}
		if strings.Contains(text, "secret-vm") {
			t.Errorf("%s holds a name given with --allow-vm", topic)
		}
		r, err := cs.ReadResource(t.Context(), &mcp.ReadResourceParams{URI: helpResourcePrefix + topic})
		if err != nil {
			t.Fatal(err)
		}
		if len(r.Contents) != 1 || r.Contents[0].Text != text || r.Contents[0].MIMEType != "text/markdown" {
			t.Errorf("the resource of %s differs from the tool", topic)
		}
		if !strings.Contains(helpText("overview"), "| `"+topic+"` |") {
			t.Errorf("overview does not list the topic %s", topic)
		}
	}
	_, overview := call(t, cs, "tweezers_help", nil)
	for _, want := range []string{"| `--allow-power` | permitted |", "| `--allow-exec` | not permitted |", "| Text per `vm_type` call | 500 characters |"} {
		if !strings.Contains(overview, want) {
			t.Errorf("overview lacks %q", want)
		}
	}
	if in := cs.InitializeResult().Instructions; !strings.Contains(in, "tweezers_help") || !strings.Contains(in, strings.Join(helpTopics, ", ")) {
		t.Errorf("the instructions do not name the help: %s", in)
	}
}

func TestOverviewListsEveryTool(t *testing.T) {
	list, err := connect(t, Deps{Worker: &fake{}}).ListTools(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}
	_, section, _ := strings.Cut(helpText("overview"), "## Tools at a glance\n")
	section, _, _ = strings.Cut(section, "\n## ")
	var names []string
	for _, tool := range list.Tools {
		names = append(names, tool.Name)
		if strings.Count(section, "| `"+tool.Name+"` |") != 1 {
			t.Errorf("overview does not list %s once", tool.Name)
		}
	}
	for _, line := range strings.Split(section, "\n") {
		if cells := strings.Split(line, "|"); len(cells) > 2 && strings.Contains(cells[2], "`") {
			if name := strings.Trim(cells[2], " `"); !slices.Contains(names, name) {
				t.Errorf("overview lists %s, which is not a tool", name)
			}
		}
	}
}

func TestHelpIsRecorded(t *testing.T) {
	path := filepath.Join(t.TempDir(), "audit.jsonl")
	logger, err := audit.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	cs := connect(t, Deps{Worker: &fake{}, Audit: logger})
	call(t, cs, "tweezers_help", map[string]any{"topic": "limits"})
	res, text := call(t, cs, "tweezers_help", map[string]any{"topic": "Pa55word"})
	if !res.IsError || !strings.Contains(text, "overview, input") {
		t.Errorf("unknown topic: %s", text)
	}
	logger.Close()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if log := string(b); strings.Count(log, "\n") != 2 || !strings.Contains(log, `"detail":"limits"`) ||
		!strings.Contains(log, `"detail":"invalid arguments"`) || strings.Contains(log+text, "Pa55word") {
		t.Errorf("audit log: %s", log)
	}
}
