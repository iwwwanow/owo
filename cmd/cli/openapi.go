package main

import (
	"context"
	"fmt"
	"io"
	"os"

	"github.com/iwwwanow/owo/internal/packages/config"
	"github.com/iwwwanow/owo/internal/packages/openapi31"
	"github.com/iwwwanow/owo/internal/packages/serviceclient"
)

type openAPIClient interface {
	GetModuleOpenAPI(ctx context.Context) ([]byte, error)
}

var cliOpenAPIDial = defaultOpenAPIClient

func defaultOpenAPIClient(addr string) (openAPIClient, io.Closer, error) {
	conn, err := serviceclientDial(addr)
	if err != nil {
		return nil, nil, err
	}
	return serviceclient.New(conn), conn, nil
}

func printOpenAPIUsage(out io.Writer) {
	fmt.Fprintln(out, "Usage: owo openapi [--base path]")
	fmt.Fprintln(out, "Prints the merged OpenAPI 3.1 document (gateway + active server modules).")
	fmt.Fprintln(out, "Environment:")
	fmt.Fprintln(out, "  CORE_ADDR  Core gRPC address (default "+config.DefaultCoreAddr+")")
}

func runOpenAPI(args []string, out io.Writer) int {
	basePath := ""
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "help", "-h", "--help":
			printOpenAPIUsage(out)
			return 0
		case "--base":
			if i+1 >= len(args) {
				fmt.Fprintln(out, "--base requires a path")
				return 2
			}
			basePath = args[i+1]
			i++
		default:
			fmt.Fprintf(out, "unknown openapi argument: %s\n", args[i])
			return 2
		}
	}
	base := openapi31.GatewayJSON()
	if basePath != "" {
		data, err := os.ReadFile(basePath)
		if err != nil {
			return writeCommandError(out, err)
		}
		base = data
	}
	addr := cliGetenv("CORE_ADDR")
	if addr == "" {
		addr = config.DefaultCoreAddr
	}
	client, closer, err := cliOpenAPIDial(addr)
	if err != nil {
		return writeCommandError(out, err)
	}
	defer func() { _ = closer.Close() }()
	fragment, err := client.GetModuleOpenAPI(context.Background())
	if err != nil {
		return writeCommandError(out, err)
	}
	if len(fragment) == 0 {
		_, _ = out.Write(base)
		return 0
	}
	merged, err := openapi31.MergeSpec(base, fragment)
	if err != nil {
		return writeCommandError(out, err)
	}
	_, _ = out.Write(merged)
	return 0
}
