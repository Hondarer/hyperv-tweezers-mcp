// Package cli implements "tweezers tools" and "tweezers call", which use the tools of a running session (package
// session) from a shell.
package cli

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"os"
	"os/signal"
	"path/filepath"
	"slices"
	"strings"
	"syscall"

	"github.com/google/jsonschema-go/jsonschema"
	"github.com/modelcontextprotocol/go-sdk/jsonrpc"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/hondarer/hyperv-tweezers-mcp/internal/session"
	"github.com/hondarer/hyperv-tweezers-mcp/internal/tools"
	"github.com/hondarer/hyperv-tweezers-mcp/internal/version"
)

// Exit codes, also of the other commands of tweezers.
const (
	ExitOK          = 0
	ExitFailure     = 1
	ExitUsage       = 2
	ExitUnfinished  = 3
	ExitNoSession   = 4
	ExitInterrupted = 5
)

const exitCodes = `
exit codes:
  0  success, or help was printed
  1  the tool reported an error, or its result could not be stored
  2  wrong usage; no tool was called
  3  vm_wait timed out, or an operation goes on (call)
  4  no session, or the connection to it was lost
  5  interrupted
`

const callSynopsis = `usage: tweezers call TOOL [--session NAME] [--json FILE] [--image FILE] [--field KEY] [KEY=VALUE ...]
`

const callAbout = `
Calls a tool of a running session and prints its result. "tweezers tools" lists the tools.

arguments:
  KEY=VALUE    a text, an integer, or true or false
  KEY=@FILE    the contents of a UTF-8 file; write @@ for a value that starts with @
  KEY=@-       the same from standard input

"text" of vm_type and "script" of vm_exec may hold a password, so they are taken only from a file, from standard
input or with --json. One line ending at the end of "text" is removed.

options:
  --session NAME  session to use (default: $TWEEZERS_SESSION, or "default")
  --json FILE     take the arguments from a JSON object; - is standard input. KEY=VALUE replaces its keys.
  --image FILE    save the screen to this PNG file, which stays, instead of the folder of the session, whose images
                  are deleted when the session ends
  --field KEY     print only this value of the result, a text without quotes; nothing if the value is empty. The path of
                  an image goes to standard error then.

A JSON result is printed on one line. An image is saved, and its path is printed as "image: PATH".

An operation that takes longer than 50 seconds goes on. The result then holds "operation", the number for
vm_operation_status, and the exit code is 3. With --field and a value that is not there yet, the result is printed to
standard error.
` + exitCodes + `
examples:
  tweezers call vm_screenshot vm=my-test-vm
  tweezers call vm_mouse vm=my-test-vm action=click x=100 y=200
  tweezers call vm_exec vm=my-test-vm script=@check.ps1 --field stdout
  tweezers call vm_operation_status operation=7f3a91c2-12 wait=true --field stdout
`

const toolsSynopsis = `usage: tweezers tools [--session NAME] [--schema] [--instructions] [TOOL ...]
`

const toolsAbout = `
Lists the tools of a running session with the first sentence of their descriptions.

options:
  --session NAME  session to use (default: $TWEEZERS_SESSION, or "default")
  --schema        print the full descriptions and the input schemas as JSON
  --instructions  print the notes that an MCP client gets
` + exitCodes

// IO holds the standard streams of a command.
type IO struct {
	In       io.Reader
	Out, Err io.Writer
}

// command is what both commands have in common.
type command struct {
	IO
	name, synopsis, about string
	flags                 *flag.FlagSet
	session               *string
}

func newCommand(std IO, name, synopsis, about string) *command {
	c := &command{IO: std, name: name, synopsis: synopsis, about: about, flags: flag.NewFlagSet(name, flag.ContinueOnError)}
	c.flags.SetOutput(io.Discard)
	c.session = c.flags.String("session", "", "")
	return c
}

// OptionNames returns the names of the options of both commands for the check of the documents.
func OptionNames() []string {
	var names []string
	for _, c := range []*command{newCall(IO{}).command, newTools(IO{}).command} {
		c.flags.VisitAll(func(f *flag.Flag) { names = append(names, "--"+f.Name) })
	}
	return names
}

// parse returns the arguments that are not options, which may stand anywhere. done tells that help or an error
// was printed.
func (c *command) parse(args []string) (rest []string, code int, done bool) {
	if len(args) > 0 && args[0] == "help" {
		args = []string{"--help"}
	}
	for {
		err := c.flags.Parse(args)
		if errors.Is(err, flag.ErrHelp) {
			fmt.Fprint(c.Out, c.synopsis, c.about)
			return nil, ExitOK, true
		}
		if err != nil {
			// The error of the flag package quotes the argument.
			return nil, c.usage("an option is unknown or has no valid value"), true
		}
		if c.flags.NArg() == 0 {
			return rest, 0, false
		}
		rest = append(rest, c.flags.Arg(0))
		args = c.flags.Args()[1:]
	}
}

func (c *command) usage(message string) int {
	fmt.Fprintf(c.Err, "tweezers %s: %s\n%sRun 'tweezers %s --help' for help.\n", c.name, message, c.synopsis, c.name)
	return ExitUsage
}

func (c *command) fail(code int, err error) int {
	fmt.Fprintf(c.Err, "tweezers %s: %v\n", c.name, err)
	return code
}

// connect opens an MCP connection to the session. The caller closes the net.Conn: closing the MCP session would
// wait for a call that was interrupted.
func (c *command) connect(ctx context.Context) (*mcp.ClientSession, net.Conn, error) {
	conn, err := session.Dial(session.Name(*c.session))
	if err != nil {
		return nil, nil, err
	}
	client := mcp.NewClient(&mcp.Implementation{Name: "tweezers-cli", Version: version.Version}, nil)
	cs, err := client.Connect(ctx, &mcp.IOTransport{Reader: conn, Writer: conn}, nil)
	if err != nil {
		conn.Close()
		return nil, nil, errLost
	}
	return cs, conn, nil
}

var errLost = errors.New("the connection to the session was lost")

// failure returns the exit code of an error from connect or from a request.
func (c *command) failure(ctx context.Context, err error) int {
	var answered *jsonrpc.Error
	switch {
	case ctx.Err() != nil:
		return c.fail(ExitInterrupted, errors.New("interrupted"))
	case errors.Is(err, session.ErrNotRunning), errors.Is(err, errLost):
		return c.fail(ExitNoSession, err)
	case errors.As(err, &answered):
		return c.fail(ExitFailure, err)
	}
	return c.fail(ExitNoSession, errLost)
}

func interruptible() (context.Context, context.CancelFunc) {
	return signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
}

func listTools(ctx context.Context, cs *mcp.ClientSession) ([]*mcp.Tool, error) {
	var list []*mcp.Tool
	for t, err := range cs.Tools(ctx, nil) {
		if err != nil {
			return nil, err
		}
		list = append(list, t)
	}
	return list, nil
}

type toolsCommand struct {
	*command
	schema, instructions *bool
}

func newTools(std IO) toolsCommand {
	c := newCommand(std, "tools", toolsSynopsis, toolsAbout)
	return toolsCommand{c, c.flags.Bool("schema", false, ""), c.flags.Bool("instructions", false, "")}
}

// Tools runs "tweezers tools" and returns the exit code.
func Tools(args []string, std IO) int {
	c := newTools(std)
	names, code, done := c.parse(args)
	if done {
		return code
	}
	ctx, stop := interruptible()
	defer stop()
	cs, conn, err := c.connect(ctx)
	if err != nil {
		return c.failure(ctx, err)
	}
	defer conn.Close()
	if *c.instructions {
		fmt.Fprintln(c.Out, strings.TrimSpace(cs.InitializeResult().Instructions))
		return ExitOK
	}
	list, err := listTools(ctx, cs)
	if err != nil {
		return c.failure(ctx, err)
	}
	if len(names) != 0 {
		for _, name := range names {
			if !slices.ContainsFunc(list, func(t *mcp.Tool) bool { return t.Name == name }) {
				return c.usage("unknown tool")
			}
		}
		list = slices.DeleteFunc(list, func(t *mcp.Tool) bool { return !slices.Contains(names, t.Name) })
	}
	if *c.schema {
		type tool struct {
			Name        string `json:"name"`
			Description string `json:"description"`
			InputSchema any    `json:"inputSchema"`
		}
		out := make([]tool, len(list))
		for i, t := range list {
			out[i] = tool{t.Name, t.Description, t.InputSchema}
		}
		enc := newEncoder(c.Out)
		enc.SetIndent("", "  ")
		_ = enc.Encode(out)
		return ExitOK
	}
	width := 0
	for _, t := range list {
		width = max(width, len(t.Name))
	}
	for _, t := range list {
		first, _, more := strings.Cut(t.Description, ". ")
		if more {
			first += "."
		}
		fmt.Fprintf(c.Out, "%-*s  %s\n", width, t.Name, first)
	}
	return ExitOK
}

type callCommand struct {
	*command
	json, image, field *string
}

func newCall(std IO) callCommand {
	c := newCommand(std, "call", callSynopsis, callAbout)
	return callCommand{c, c.flags.String("json", "", ""), c.flags.String("image", "", ""), c.flags.String("field", "", "")}
}

// Call runs "tweezers call" and returns the exit code.
func Call(args []string, std IO) int {
	c := newCall(std)
	rest, code, done := c.parse(args)
	switch {
	case done:
		return code
	case len(rest) == 0 || strings.Contains(rest[0], "="):
		return c.usage("the name of the tool comes before its arguments")
	}
	if *c.image != "" {
		if err := checkImage(*c.image); err != nil {
			return c.usage("--image: " + err.Error())
		}
	}
	ctx, stop := interruptible()
	defer stop()
	cs, conn, err := c.connect(ctx)
	if err != nil {
		return c.failure(ctx, err)
	}
	defer conn.Close()
	list, err := listTools(ctx, cs)
	if err != nil {
		return c.failure(ctx, err)
	}
	i := slices.IndexFunc(list, func(t *mcp.Tool) bool { return t.Name == rest[0] })
	if i < 0 {
		return c.usage("unknown tool; list the tools with: tweezers tools")
	}
	if *c.field != "" {
		out, err := toSchema(list[i].OutputSchema)
		if err != nil || out.Properties[*c.field] == nil && !slices.Contains(tools.ScreenFields(rest[0]), *c.field) {
			return c.usage("--field: the result of this tool has no such value")
		}
	}
	in, err := toSchema(list[i].InputSchema)
	if err != nil {
		return c.fail(ExitFailure, fmt.Errorf("the input schema of the tool: %w", err))
	}
	values, err := arguments(in, rest[1:], *c.json, c.In)
	if err != nil {
		return c.usage(err.Error())
	}
	res, err := cs.CallTool(ctx, &mcp.CallToolParams{Name: rest[0], Arguments: values})
	if err != nil {
		return c.failure(ctx, err)
	}
	if code, err = c.print(res); err != nil {
		return c.fail(code, err)
	}
	return code
}

func toSchema(v any) (*jsonschema.Schema, error) {
	b, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}
	var s jsonschema.Schema
	return &s, json.Unmarshal(b, &s)
}

// checkImage finds before the call what would prevent saving the image after it.
func checkImage(path string) error {
	if info, err := os.Stat(path); err == nil && info.IsDir() {
		return errors.New("this is a folder")
	}
	if info, err := os.Stat(filepath.Dir(path)); err != nil || !info.IsDir() {
		return errors.New("its folder does not exist")
	}
	return nil
}

// print prints the result and returns the exit code. Tools that have a sentence for the reader print that and not
// their JSON, whose values --field can still select.
func (c callCommand) print(res *mcp.CallToolResult) (int, error) {
	var texts []string
	var images [][]byte
	object, _ := res.StructuredContent.(map[string]any)
	structured := object != nil
	for _, content := range res.Content {
		switch content := content.(type) {
		case *mcp.TextContent:
			var data map[string]any
			if !res.IsError && json.Unmarshal([]byte(content.Text), &data) == nil {
				if object == nil {
					object = data // of a tool that returns the screen
				}
				continue
			}
			texts = append(texts, strings.TrimSuffix(content.Text, "\n"))
		case *mcp.ImageContent:
			images = append(images, content.Data)
		}
	}
	if res.IsError {
		return ExitFailure, errors.New(strings.Join(texts, "\n"))
	}
	code := ExitOK
	if object["reached"] == false || object["operation"] != nil && (object["state"] == "running" || object["state"] == "waiting") {
		code = ExitUnfinished
	}

	paths := c.Out
	var err error
	switch _, found := object[*c.field]; {
	case *c.field != "":
		paths = c.Err // standard output holds only the value
		if found || code == ExitOK {
			err = c.printField(object[*c.field])
		} else {
			// Nothing at all would look like an empty value.
			err = newEncoder(c.Err).Encode(object)
		}
	case structured && len(texts) == 0:
		err = newEncoder(c.Out).Encode(object)
	default:
		for _, text := range texts {
			fmt.Fprintln(c.Out, text)
		}
	}
	if err != nil {
		return ExitFailure, err
	}
	for _, image := range images {
		path, err := c.save(image)
		if err != nil {
			return ExitFailure, fmt.Errorf("the tool was called and what it does is done, but its image could not be saved: %w", withoutPath(err))
		}
		fmt.Fprintln(paths, "image:", path)
	}
	if *c.image != "" && len(images) == 0 {
		fmt.Fprintln(c.Err, "tweezers call: the tool returned no image, so --image had no effect")
	}
	return code, nil
}
func (c callCommand) save(png []byte) (string, error) {
	if *c.image == "" {
		return session.SaveImage(session.Name(*c.session), png)
	}
	path, err := filepath.Abs(*c.image)
	if err != nil {
		return "", err
	}
	return path, os.WriteFile(path, png, 0o600)
}

func (c callCommand) printField(value any) error {
	switch value := value.(type) {
	case nil: // the tool leaves out empty values
		return nil
	case string:
		_, err := io.WriteString(c.Out, strings.TrimSuffix(value, "\n")+"\n")
		return err
	default:
		return newEncoder(c.Out).Encode(value)
	}
}

func newEncoder(w io.Writer) *json.Encoder {
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	return enc
}
