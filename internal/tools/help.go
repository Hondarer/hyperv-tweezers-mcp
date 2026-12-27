package tools

import (
	"cmp"
	"context"
	"embed"
	"fmt"
	"slices"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/hondarer/hyperv-tweezers-mcp/internal/audit"
	"github.com/hondarer/hyperv-tweezers-mcp/internal/guest"
	"github.com/hondarer/hyperv-tweezers-mcp/internal/policy"
	"github.com/hondarer/hyperv-tweezers-mcp/internal/version"
)

// helpFS holds one guide per topic.
//
//go:embed help/*.md
var helpFS embed.FS

// helpTopics lists the topics in display order. Each one is a file in help/ and an MCP resource.
var helpTopics = []string{"overview", "input", "power", "exec", "files", "linux", "wait", "configure", "create", "policy", "limits", "shell"}

const helpResourcePrefix = "tweezers://help/"

type helpIn struct {
	Topic string `json:"topic,omitempty" jsonschema:"overview (default), input, power, exec, files, linux, wait, configure, create, policy, limits or shell"`
}

func (d Deps) addHelp(s *server) {
	addTool(s, &mcp.Tool{
		Name:        "tweezers_help",
		Description: "Return the usage guide of tweezers for a topic: how to use the tools together, what is permitted, and the limits.",
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true, OpenWorldHint: new(false)},
	}, d.help, oneOf("topic", helpTopics))
	for _, topic := range helpTopics {
		uri := helpResourcePrefix + topic
		title := strings.TrimPrefix(strings.SplitN(helpText(topic), "\n", 2)[0], "# ")
		s.AddResource(&mcp.Resource{
			URI: uri, Name: "help-" + topic, Title: title, Description: "tweezers usage guide: " + title, MIMEType: "text/markdown",
		}, func(context.Context, *mcp.ReadResourceRequest) (*mcp.ReadResourceResult, error) {
			return &mcp.ReadResourceResult{Contents: []*mcp.ResourceContents{{URI: uri, MIMEType: "text/markdown", Text: d.helpTopic(topic)}}}, nil
		})
	}
}

func (d Deps) help(ctx context.Context, _ *mcp.CallToolRequest, in helpIn) (*mcp.CallToolResult, any, error) {
	topic := cmp.Or(in.Topic, "overview")
	var err error
	if !slices.Contains(helpTopics, topic) {
		// Neither the record nor the error quotes the topic: it may be text sent to the wrong tool.
		topic, err = "invalid topic", fmt.Errorf("unknown topic; use one of: %s", strings.Join(helpTopics, ", "))
	}
	if err := d.record(ctx, audit.Record{Tool: "tweezers_help", Detail: topic}, err); err != nil {
		return nil, nil, err
	}
	return text(d.helpTopic(topic)), nil, nil
}

// helpTopic returns the guide of a topic. overview and limits start with the settings of this server.
func (d Deps) helpTopic(topic string) string {
	if topic == "overview" || topic == "limits" {
		return d.settings() + "\n" + helpText(topic)
	}
	return helpText(topic)
}

func helpText(topic string) string {
	b, err := helpFS.ReadFile("help/" + topic + ".md")
	if err != nil {
		panic(err) // the file is embedded; the tests read every topic
	}
	return string(b)
}

// settings describes this server as Markdown. The numbers come from the constants that the tools check, so
// that the guides need not repeat them. The names given with --allow-vm are left out: they may name VMs that
// vm_list does not show, for example because they do not exist.
func (d Deps) settings() string {
	var sb strings.Builder
	sb.WriteString("# Settings of this server\n\n| Item | Value |\n| --- | --- |\n")
	row := func(item, format string, a ...any) {
		fmt.Fprintf(&sb, "| %s | %s |\n", item, fmt.Sprintf(format, a...))
	}
	row("Version", "%s", version.Version)
	p := d.Policy.Permitted()
	for _, o := range []struct {
		name             string
		all              bool
		permitted, known []string
	}{
		{"input", p.Input, nil, nil},
		{"power", false, p.Power, policy.PowerActions},
		{"checkpoint", false, p.Checkpoint, policy.CheckpointActions},
		{"exec", p.Exec, nil, nil},
		{"copy-to", len(p.CopyTo) != 0, nil, nil},
		{"copy-from", len(p.CopyFrom) != 0, nil, nil},
		{"iso", len(p.ISO) != 0, nil, nil},
		{"switch", len(p.Switches) != 0, nil, nil},
		{"create", p.Create, nil, nil},
	} {
		state := "not permitted"
		if o.all || len(o.known) != 0 && len(o.permitted) == len(o.known) {
			state = "permitted"
		} else if len(o.permitted) != 0 {
			state = "only " + strings.Join(o.permitted, ", ")
		}
		row(fmt.Sprintf("`--allow-%s`", o.name), "%s", state)
	}
	most := func(option string, n int, unit string) {
		if n == 0 {
			row(option, "not permitted")
		} else {
			row(option, "up to %d%s", n, unit)
		}
	}
	most("`--max-cpu`", p.MaxCPU, " processors")
	most("`--max-memory`", p.MaxMemoryMB, " MB")
	if p.Create {
		row("New VMs", "up to %d VMs at a time, each with up to %d processors and %d MB; disks from an ISO file up to %d GB", p.MaxVMs, p.CreateMaxCPU, p.CreateMaxMemoryMB, p.MaxDiskGB)
	}
	if len(p.CopyTo)+len(p.CopyFrom) != 0 {
		row("Copied file", "up to %d MB", p.CopyLimitMB)
	}
	if d.HideDisabled {
		row("Tools that are not permitted", "not in the list of tools (`--hide-disabled-tools`)")
	}
	row("Allowed VMs", "call `vm_list`")
	row("Text per `vm_type` call", "%d characters", maxText)
	row("Wheel steps per `vm_mouse` call", "%d", maxScroll)
	row("Wait for a still screen", "up to %d seconds", timeoutMs/1000)
	row("Answer of a call that may take long (topic `overview`)", "within %d seconds, with a number for `vm_operation_status` if the operation goes on", int(answerWithin.Seconds()))
	row("Results for `vm_operation_status`", "kept for %d minutes, the newest %d", int(keepResults.Minutes()), maxResults)
	row("Operations that go on at the same time", "%d", maxUnfinished)
	row("Operation on power, checkpoints or settings", "up to %d seconds", manageTimeoutMs/1000)
	row("Name of a checkpoint or a new VM", "%d characters", maxName)
	row("Script of `vm_exec`", "%d bytes", maxScript)
	row("Time limit of `vm_exec`", "%d seconds by default, up to %d", defaultExecSeconds, maxExecSeconds)
	row("Output of `vm_exec`", "%d characters each for `stdout` and `stderr`", guest.MaxOutput)
	return sb.String()
}
