package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"

	"github.com/hondarer/hyperv-tweezers-mcp/internal/cred"
	"github.com/hondarer/hyperv-tweezers-mcp/internal/doctor"
	"github.com/hondarer/hyperv-tweezers-mcp/internal/worker"
)

const doctorSynopsis = "usage: tweezers doctor [options]\n"

const doctorAbout = `
Checks the host and server options without signing in or creating the audit log.
Exits with 1 for errors, 0 for warnings alone or success, and 2 for wrong usage.

options:
`

func doctorMain(args []string, stdout, stderr io.Writer) int {
	var o options
	fs := flag.NewFlagSet("doctor", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	o.addTo(fs)
	switch err := o.read(fs, args); {
	case errors.Is(err, flag.ErrHelp), len(args) > 0 && isHelp(args[0]):
		fmt.Fprint(stdout, doctorSynopsis, doctorAbout)
		fs.SetOutput(stdout)
		fs.PrintDefaults()
		return 0
	case err != nil:
		return failUsage(stderr, "tweezers doctor", doctorSynopsis, err.Error())
	case fs.NArg() != 0:
		return failUsage(stderr, "tweezers doctor", doctorSynopsis, fmt.Sprintf("unexpected argument %q", fs.Arg(0)))
	}
	c := doctor.Config{Policy: o.policy, Accounts: cred.List, AuditLog: o.auditLog}
	if path, err := workerPath(o.worker); err == nil {
		client := worker.NewClient(path)
		defer client.Close()
		c.Worker = client
	}
	code := 0
	for _, check := range c.Run(context.Background()) {
		fmt.Fprintf(stdout, "%-7s %s: %s", check.Status, check.Item, check.Detail)
		if check.Fix != "" {
			fmt.Fprint(stdout, ". ", check.Fix)
		}
		fmt.Fprintln(stdout)
		if check.Status == "error" {
			code = 1
		}
	}
	return code
}
