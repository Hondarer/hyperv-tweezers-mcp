package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"golang.org/x/sys/windows"
	"golang.org/x/term"

	"github.com/hondarer/hyperv-tweezers-mcp/internal/cli"
	"github.com/hondarer/hyperv-tweezers-mcp/internal/session"
	"github.com/hondarer/hyperv-tweezers-mcp/internal/version"
)

const sessionSynopsis = `usage: tweezers session start [--session NAME] [options]
       tweezers session status [--session NAME]
       tweezers session list
       tweezers session stop [--session NAME]
`

const sessionAbout = `
Keeps the tools running for agents that cannot register an MCP server. Such an agent uses "tweezers tools" and
"tweezers call". The user starts the session in a terminal of their own and decides there what it may do.

commands:
  start   start a session; it runs in this terminal until Ctrl+C or "session stop"
  status  print the state of a session as one line of JSON
  list    print the states of the running sessions, one line of JSON each
  stop    end a session

Images of the screen that "tweezers call" saves for a session are deleted when it ends.

environment variables:
  TWEEZERS_SESSION      name of the session without --session (default: "default")
  TWEEZERS_SESSION_DIR  folder of the session files (default: %LOCALAPPDATA%\tweezers\sessions)

exit codes:
  0  success, or help was printed
  1  the operation failed
  2  wrong usage, or start was not run in a terminal
  4  no such session is running

options of start, besides --session:
`

// stdinIsTerminal is replaced in tests.
var stdinIsTerminal = func() bool { return term.IsTerminal(int(os.Stdin.Fd())) }

func startFlags() (*options, *string, *flag.FlagSet) {
	fs := flag.NewFlagSet("session", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	var o options
	o.addTo(fs)
	return &o, fs.String("session", "", "`name` of the session (default: $TWEEZERS_SESSION, or \"default\")"), fs
}

func sessionMain(args []string, stdout, stderr io.Writer) int {
	usage := func(message string) int { return failUsage(stderr, "tweezers session", sessionSynopsis, message) }
	if len(args) == 0 {
		return usage("a command is required: start, status, list or stop")
	}
	command := args[0]
	if isHelp(command) || len(args) > 1 && args[1] == "help" {
		command, args = "start", []string{"start", "--help"}
	}
	o, name, fs := startFlags()
	switch command {
	case "start":
	case "status", "stop":
		fs = flag.NewFlagSet("session", flag.ContinueOnError)
		fs.SetOutput(io.Discard)
		name = fs.String("session", "", "")
	case "list":
		fs = flag.NewFlagSet("session", flag.ContinueOnError)
		fs.SetOutput(io.Discard)
	default:
		return usage(fmt.Sprintf("unknown command %q; use start, status, list or stop", command))
	}
	switch err := o.read(fs, args[1:]); {
	case errors.Is(err, flag.ErrHelp):
		_, _, fs := startFlags()
		fmt.Fprint(stdout, sessionSynopsis, sessionAbout)
		fs.SetOutput(stdout)
		fs.PrintDefaults()
		return cli.ExitOK
	case err != nil:
		return usage(err.Error())
	case fs.NArg() != 0:
		return usage(fmt.Sprintf("unexpected argument %q", fs.Arg(0)))
	}

	var err error
	switch command {
	case "start":
		if !stdinIsTerminal() {
			return usage("a session is started by the user in a terminal of their own (such as Windows Terminal), because it decides what an agent may do; standard input is not a terminal here")
		}
		err = startSession(*o, session.Name(*name), stdout)
	case "status":
		var state session.State
		if state, err = session.Status(session.Name(*name)); err == nil {
			err = json.NewEncoder(stdout).Encode(state)
		}
	case "list":
		var states []session.State
		states, err = session.List()
		for _, state := range states {
			_ = json.NewEncoder(stdout).Encode(state)
		}
	case "stop":
		err = session.Stop(session.Name(*name))
	}
	if err != nil {
		fmt.Fprintln(stderr, "tweezers:", err)
		if errors.Is(err, session.ErrNotRunning) {
			return cli.ExitNoSession
		}
		return cli.ExitFailure
	}
	return cli.ExitOK
}

func startSession(o options, name string, stdout io.Writer) error {
	server, closeTools, err := newServer(o)
	if err != nil {
		return err
	}
	defer closeTools()
	state := session.State{
		Name: name, PID: os.Getpid(), Started: time.Now().Truncate(time.Second), Version: version.Version,
		Elevated:   windows.GetCurrentProcessToken().IsElevated(),
		AllowedVMs: append([]string{}, o.policy.AllowVMs...), Permitted: o.policy.Permitted(),
	}
	if o.auditLog != "" {
		if state.AuditLog, err = filepath.Abs(o.auditLog); err != nil {
			return err
		}
	}
	// Go reports the closing of the terminal as SIGTERM.
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := session.Serve(ctx, state, server, func() { describe(stdout, state) }); err != nil {
		return err
	}
	fmt.Fprintf(stdout, "Session %q ended.\n", name)
	return nil
}

// describe tells the user what the session allows.
func describe(w io.Writer, s session.State) {
	fmt.Fprintf(w, "Session %q is running. An agent can use it with \"tweezers tools\" and \"tweezers call\".\n", s.Name)
	if len(s.AllowedVMs) == 0 && s.Permitted.Create {
		fmt.Fprintln(w, "  VMs:        only those that tweezers created")
	} else if len(s.AllowedVMs) == 0 {
		fmt.Fprintln(w, "  VMs:        none; no VM can be used without --allow-vm")
	} else {
		fmt.Fprintf(w, "  VMs:        %s\n", strings.Join(s.AllowedVMs, ", "))
	}
	permitted := "view the screen"
	if s.Permitted.Input {
		permitted += ", input"
	}
	if len(s.Permitted.Power) != 0 {
		permitted += ", power (" + strings.Join(s.Permitted.Power, ", ") + ")"
	}
	if len(s.Permitted.Checkpoint) != 0 {
		permitted += ", checkpoint (" + strings.Join(s.Permitted.Checkpoint, ", ") + ")"
	}
	if s.Permitted.Exec {
		permitted += ", exec"
	}
	if s.Permitted.MaxCPU != 0 {
		permitted += fmt.Sprintf(", up to %d processors", s.Permitted.MaxCPU)
	}
	if s.Permitted.MaxMemoryMB != 0 {
		permitted += fmt.Sprintf(", up to %d MB of memory", s.Permitted.MaxMemoryMB)
	}
	if s.Permitted.Create {
		permitted += fmt.Sprintf(", create and delete VMs (up to %d at a time)", s.Permitted.MaxVMs)
	}
	fmt.Fprintf(w, "  permitted:  %s\n", permitted)
	for _, l := range []struct {
		name   string
		values []string
	}{
		{"copy to VMs from", s.Permitted.CopyTo}, {"copy from VMs to", s.Permitted.CopyFrom},
		{"ISO files in", s.Permitted.ISO}, {"switches", s.Permitted.Switches}, {"templates", s.Permitted.Templates},
	} {
		if len(l.values) != 0 {
			fmt.Fprintf(w, "  %s: %s\n", l.name, strings.Join(l.values, ", "))
		}
	}
	if s.AuditLog == "" {
		fmt.Fprintln(w, "  audit log:  none")
	} else {
		fmt.Fprintf(w, "  audit log:  %s\n", s.AuditLog)
	}
	if s.Elevated {
		fmt.Fprintln(w, "This session is elevated: until it ends, every program that runs as you can operate these VMs without elevation.")
	}
	fmt.Fprintln(w, "Press Ctrl+C to end the session.")
}
