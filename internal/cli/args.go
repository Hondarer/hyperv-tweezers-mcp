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
	seen := map[string]bool{}
	for _, pair := range pairs {
		key, value, ok := strings.Cut(pair, "=")
		if !ok {
			return nil, errors.New("arguments have the form KEY=VALUE")
		}
		prop := schema.Properties[key]
		if prop == nil {
			return nil, tools.UnknownArgument(schema)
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
		args[key] = convert(prop, value)
	}
	if err := tools.CheckArguments(schema, args); err != nil {
		return nil, err
	}
	return args, nil
}

// withoutPath drops the path from the error of a file operation.
func withoutPath(err error) error {
	var pathErr *fs.PathError
	if errors.As(err, &pathErr) {
		return fmt.Errorf("the file cannot be used: %w", pathErr.Err)
	}
	return err
}

// convert returns the value with the type that the schema asks for. The tools take only these types. A value that
// does not have the type stays a text, which CheckArguments refuses.
func convert(schema *jsonschema.Schema, value string) any {
	switch schema.Type {
	case "integer":
		if n, err := strconv.Atoi(strings.TrimSpace(value)); err == nil {
			return n
		}
	case "boolean":
		switch strings.TrimSpace(value) {
		case "true":
			return true
		case "false":
			return false
		}
	}
	return value
}
