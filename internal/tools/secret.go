package tools

const (
	argText   = "text"   // of vm_type
	argScript = "script" // of vm_exec
)

// SecretArgs names the arguments that may hold a password. They are never taken from a command line, which
// other programs can read.
var SecretArgs = []string{argText, argScript}

// IsLine reports whether the argument is a line of text, so that the line ending of a file that holds it does not
// belong to it.
func IsLine(arg string) bool { return arg == argText }
