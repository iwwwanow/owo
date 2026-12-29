package main

import (
	"fmt"
	"io"
	"os"
)

const version = "dev"

func printUsage(out io.Writer) {
	fmt.Fprintln(out, "Usage: owo <command>")
	fmt.Fprintln(out, "Commands:")
	fmt.Fprintln(out, "  help       Show this help")
	fmt.Fprintln(out, "  version    Print version")
	fmt.Fprintln(out, "  extensions Manage extensions (see 'owo extensions --help')")
	fmt.Fprintln(out, "  openapi    Print merged OpenAPI 3.1 document")
}

func run(args []string, out io.Writer) int {
	if len(args) == 0 {
		printUsage(out)
		return 0
	}
	switch args[0] {
	case "help", "-h", "--help":
		printUsage(out)
		return 0
	case "version", "-v", "--version":
		fmt.Fprintln(out, version)
		return 0
	case "extensions":
		return runExtensions(args[1:], out)
	case "openapi":
		return runOpenAPI(args[1:], out)
	default:
		fmt.Fprintf(out, "unknown command: %s\n", args[0])
		printUsage(out)
		return 2
	}
}

var (
	args               = os.Args
	stdout   io.Writer = os.Stdout
	exitFunc           = os.Exit
)

func main() {
	exitFunc(run(args[1:], stdout))
}
