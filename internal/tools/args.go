package tools

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/jsonschema-go/jsonschema"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/hondarer/hyperv-tweezers-mcp/internal/audit"
)

// server registers tools and checks the arguments of their calls.
type server struct {
	*mcp.Server
	offers  func(tool string) bool
	schemas map[string]*jsonschema.Schema // of the arguments, by tool
}

// limit adds to the schema of the arguments what their Go types do not tell.
type limit func(properties map[string]*jsonschema.Schema)

func oneOf(arg string, values []string) limit {
	return func(p map[string]*jsonschema.Schema) {
		for _, v := range values {
			p[arg].Enum = append(p[arg].Enum, v)
		}
	}
}

func atLeast(arg string, least int) limit {
	return func(p map[string]*jsonschema.Schema) {
		// Optional coordinates use pointers to distinguish zero from omission. The CLI needs a single type.
		p[arg].Type, p[arg].Types = "integer", nil
		p[arg].Minimum = new(float64(least))
	}
}

func between(arg string, least, most int) limit {
	return func(p map[string]*jsonschema.Schema) {
		p[arg].Minimum, p[arg].Maximum = new(float64(least)), new(float64(most))
	}
}

func length(arg string, least, most int) limit {
	return func(p map[string]*jsonschema.Schema) { p[arg].MinLength, p[arg].MaxLength = new(least), new(most) }
}

func addTool[In, Out any](s *server, t *mcp.Tool, h mcp.ToolHandlerFor[In, Out], limits ...limit) {
	if !s.offers(t.Name) {
		return
	}
	schema, err := jsonschema.For[In](nil)
	if err != nil {
		panic(err) // depends only on the type; the tests register every tool
	}
	for _, l := range limits {
		l(schema.Properties)
	}
	t.InputSchema = schema
	s.schemas[t.Name] = schema
	mcp.AddTool(s.Server, t, func(ctx context.Context, req *mcp.CallToolRequest, in In) (*mcp.CallToolResult, Out, error) {
		if c := callOf(ctx); c != nil {
			c.reached = true
		}
		return h(ctx, req, in)
	})
}

// callState belongs to one call of a tool.
type callState struct {
	id      string // audit.Record.Call
	start   time.Time
	reached bool // the arguments were accepted
}

type callKey struct{}

func callOf(ctx context.Context) *callState {
	c, _ := ctx.Value(callKey{}).(*callState)
	return c
}

var errArguments = errors.New("the arguments do not fit the input schema of the tool")

// check gives each call its number and refuses arguments that do not fit the schema. The SDK would refuse them too,
// but its errors quote values and unknown names, and either may be a password in the wrong place. The tool would
// not run, so nothing would be recorded.
func (s *server) check(d Deps) mcp.Middleware {
	return func(next mcp.MethodHandler) mcp.MethodHandler {
		return func(ctx context.Context, method string, req mcp.Request) (mcp.Result, error) {
			r, ok := req.(*mcp.CallToolRequest)
			if !ok || r.Params == nil || s.schemas[r.Params.Name] == nil {
				return next(ctx, method, req)
			}
			state := &callState{id: audit.NewCall(), start: time.Now()}
			ctx = context.WithValue(ctx, callKey{}, state)
			var args map[string]any
			refuse := func(err error) (mcp.Result, error) {
				rec := audit.Record{Tool: r.Params.Name, Detail: "invalid arguments"}
				rec.VM, _ = args["vm"].(string)
				var res mcp.CallToolResult
				res.SetError(d.record(ctx, rec, err))
				return &res, nil
			}
			if len(r.Params.Arguments) != 0 && json.Unmarshal(r.Params.Arguments, &args) != nil {
				return refuse(errors.New("the arguments must be a JSON object"))
			}
			if err := CheckArguments(s.schemas[r.Params.Name], args); err != nil {
				return refuse(err)
			}
			res, err := next(ctx, method, req)
			if out, ok := res.(*mcp.CallToolResult); ok && out.IsError && !state.reached {
				return refuse(errArguments) // the SDK found something that CheckArguments does not know
			}
			return res, err
		}
	}
}

// CheckArguments checks the arguments of a call against the input schema of the tool. Its errors name the argument
// and what it must be. They quote neither a value nor an unknown name.
func CheckArguments(schema *jsonschema.Schema, args map[string]any) error {
	names := slices.Sorted(maps.Keys(args))
	for _, name := range names {
		if schema.Properties[name] == nil {
			return UnknownArgument(schema)
		}
	}
	for _, name := range names {
		if p := schema.Properties[name]; !fits(p, args[name]) {
			return fmt.Errorf("%s must be %s", name, describe(p))
		}
	}
	for _, name := range schema.Required {
		if _, ok := args[name]; !ok {
			return fmt.Errorf("%s is required", name)
		}
	}
	// This finds what the checks above do not know. Its error may quote a value.
	resolved, err := schema.Resolve(nil)
	if err != nil {
		return errors.New("the input schema of the tool is not valid")
	}
	if args == nil {
		args = map[string]any{}
	}
	if resolved.Validate(args) != nil {
		return errArguments
	}
	return nil
}

// UnknownArgument returns the error for an argument that the tool does not have.
func UnknownArgument(schema *jsonschema.Schema) error {
	if len(schema.Properties) == 0 {
		return errors.New("unknown argument; the tool takes none")
	}
	return fmt.Errorf("unknown argument; the tool takes: %s", strings.Join(slices.Sorted(maps.Keys(schema.Properties)), ", "))
}

func fits(p *jsonschema.Schema, value any) bool {
	switch p.Type {
	case "string":
		s, ok := value.(string)
		n := utf8.RuneCountInString(s)
		return ok && (p.Enum == nil || slices.Contains(p.Enum, value)) &&
			(p.MinLength == nil || n >= *p.MinLength) && (p.MaxLength == nil || n <= *p.MaxLength)
	case "boolean":
		_, ok := value.(bool)
		return ok
	case "integer":
		f, ok := value.(float64) // from JSON
		if n, isInt := value.(int); isInt {
			f, ok = float64(n), true
		}
		const exact = 1 << 53 // JSON numbers beyond this are not exact
		return ok && f >= -exact && f <= exact && f == float64(int64(f)) &&
			(p.Minimum == nil || f >= *p.Minimum) && (p.Maximum == nil || f <= *p.Maximum)
	}
	return true
}

// describe completes the sentence "NAME must be".
func describe(p *jsonschema.Schema) string {
	switch {
	case p.Enum != nil:
		var values []string
		for _, v := range p.Enum {
			values = append(values, fmt.Sprint(v))
		}
		return "one of: " + strings.Join(values, ", ")
	case p.Type == "boolean":
		return "true or false"
	case p.Type == "integer" && p.Minimum != nil && p.Maximum != nil:
		return fmt.Sprintf("an integer from %.0f to %.0f", *p.Minimum, *p.Maximum)
	case p.Type == "integer" && p.Minimum != nil:
		return fmt.Sprintf("an integer of %.0f or more", *p.Minimum)
	case p.Type == "integer":
		return "an integer"
	case p.MinLength != nil && p.MaxLength != nil:
		return fmt.Sprintf("a text of %d to %d characters", *p.MinLength, *p.MaxLength)
	}
	return "a text"
}
