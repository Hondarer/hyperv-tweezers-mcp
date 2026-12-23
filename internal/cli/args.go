package cli

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/google/jsonschema-go/jsonschema"

	"github.com/hondarer/hyperv-tweezers-mcp/internal/tools"
)

// The errors in this file never quote a value or an unknown key: either may be a password in the wrong place.

// arguments builds the arguments of a call from KEY=VALUE pairs and the JSON object in jsonFile, and checks them
// against the input schema of the tool.
func arguments(schema *jsonschema.Schema, pairs []string, jsonFile string, stdin io.Reader) (map[string]any, error) {
	stdinUsed := false
	read := func(name string) ([]byte, error) {
		if name != "-" {
			b, err := os.ReadFile(name)
			return bytes.TrimPrefix(b, []byte("\ufeff")), withoutPath(err)
		}
		if stdinUsed {
			return nil, errors.New("standard input can be read only once")
		}
		stdinUsed = true
		b, err := io.ReadAll(stdin)
		return bytes.TrimPrefix(b, []byte("\ufeff")), err
	}

	args := map[string]any{}
	if jsonFile != "" {
		b, err := read(jsonFile)
		if err != nil {
			return nil, fmt.Errorf("--json: %w", err)
		}
		if !utf8.Valid(b) || json.Unmarshal(b, &args) != nil || args == nil {
			return nil, errors.New("--json: this is not a JSON object in UTF-8")
		}
	}
	known := fmt.Errorf("unknown argument; the tool takes: %s", strings.Join(slices.Sorted(keys(schema)), ", "))
	seen := map[string]bool{}
	for _, pair := range pairs {
		key, value, ok := strings.Cut(pair, "=")
		if !ok {
			return nil, errors.New("arguments have the form KEY=VALUE")
		}
		prop := schema.Properties[key]
		if prop == nil {
			return nil, known
		}
		if seen[key] {
			return nil, fmt.Errorf("%s is given more than once", key)
		}
		seen[key] = true
		switch file, isFile := strings.CutPrefix(value, "@"); {
		case isFile && !strings.HasPrefix(file, "@"):
			b, err := read(file)
			if err != nil {
				return nil, fmt.Errorf("%s: %w", key, err)
			}
			if !utf8.Valid(b) {
				return nil, fmt.Errorf("%s: the contents are not UTF-8", key)
			}
			value = string(b)
			if tools.IsLine(key) {
				value = strings.TrimSuffix(strings.TrimSuffix(value, "\n"), "\r")
			}
		case slices.Contains(tools.SecretArgs, key):
			return nil, fmt.Errorf("%s is not taken from the command line, because it may hold a password; use %s=@FILE, %s=@- for standard input, or --json", key, key, key)
		case isFile:
			value = file // @@ stands for a value that starts with @
		}
		v, err := convert(prop, value)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", key, err)
		}
		args[key] = v
	}
	for key, value := range args {
		prop := schema.Properties[key]
		if prop == nil {
			return nil, known
		}
		if !fits(prop, value) {
			return nil, fmt.Errorf("%s must be: %s", key, typeOf(prop))
		}
	}
	for _, key := range schema.Required {
		if _, ok := args[key]; !ok {
			return nil, fmt.Errorf("%s is required", key)
		}
	}
	// This finds what the checks above do not know. Its error may quote a value.
	resolved, err := schema.Resolve(nil)
	if err != nil {
		return nil, fmt.Errorf("the input schema of the tool: %w", err)
	}
	if resolved.Validate(args) != nil {
		return nil, errors.New("the arguments do not fit the input schema of the tool; see it with: tweezers tools --schema TOOL")
	}
	return args, nil
}

func keys(schema *jsonschema.Schema) func(func(string) bool) {
	return func(yield func(string) bool) {
		for key := range schema.Properties {
			if !yield(key) {
				return
			}
		}
	}
}

// withoutPath drops the path from the error of a file operation.
func withoutPath(err error) error {
	var pathErr *fs.PathError
	if errors.As(err, &pathErr) {
		return fmt.Errorf("the file cannot be used: %w", pathErr.Err)
	}
	return err
}

func typeOf(schema *jsonschema.Schema) string {
	if schema.Type != "" {
		return schema.Type
	}
	return strings.Join(schema.Types, " or ")
}

// convert returns the value with the type that the schema asks for. The tools take only these types.
func convert(schema *jsonschema.Schema, value string) (any, error) {
	switch schema.Type {
	case "integer":
		n, err := strconv.Atoi(strings.TrimSpace(value))
		if err != nil {
			return nil, errors.New("this is not an integer")
		}
		return n, nil
	case "boolean":
		switch strings.TrimSpace(value) {
		case "true":
			return true, nil
		case "false":
			return false, nil
		}
		return nil, errors.New("use true or false")
	}
	return value, nil
}

func fits(schema *jsonschema.Schema, value any) bool {
	switch schema.Type {
	case "string":
		_, ok := value.(string)
		return ok
	case "boolean":
		_, ok := value.(bool)
		return ok
	case "integer":
		f, ok := value.(float64) // from --json
		_, isInt := value.(int)
		return isInt || ok && f == float64(int64(f))
	}
	return true
}
