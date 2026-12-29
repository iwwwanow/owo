package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"

	"github.com/iwwwanow/owo/internal/packages/config"
	ext "github.com/iwwwanow/owo/internal/packages/extensions"
	"github.com/iwwwanow/owo/internal/packages/serviceclient"
)

type extensionClient interface {
	ListExtensions(ctx context.Context) ([]ext.Status, error)
	GetExtension(ctx context.Context, path string) (ext.Status, error)
	InstallExtension(ctx context.Context, req ext.InstallRequest) (ext.Status, error)
	UpdateExtension(ctx context.Context, req ext.InstallRequest) (ext.Status, error)
	SetExtensionConfig(ctx context.Context, path string, patch ext.ConfigPatch) (ext.Status, error)
	ListCatalogExtensions(ctx context.Context, sourceKind, pin string) ([]ext.CatalogEntry, error)
}

var (
	cliGetenv         = os.Getenv
	cliDial           = defaultExtensionClient
	cliContext        = func() context.Context { return context.Background() }
	serviceclientDial = serviceclient.Dial
)

func defaultExtensionClient(addr string) (extensionClient, io.Closer, error) {
	conn, err := serviceclientDial(addr)
	if err != nil {
		return nil, nil, err
	}
	return serviceclient.New(conn), conn, nil
}

func printExtensionsUsage(out io.Writer) {
	fmt.Fprintln(out, "Usage: owo extensions [--json] <command>")
	fmt.Fprintln(out, "Commands:")
	fmt.Fprintln(out, "  list                                   List extensions")
	fmt.Fprintln(out, "  status <path>                          Show extension status")
	fmt.Fprintln(out, "  install <path> <location> [--source local|native|community] [--pin PIN]")
	fmt.Fprintln(out, "                                         Install local or catalog extension")
	fmt.Fprintln(out, "  update <path> <location> [--source local|native|community] [--pin PIN]")
	fmt.Fprintln(out, "                                         Update local or catalog extension")
	fmt.Fprintln(out, "  catalog --source native|community --pin PIN")
	fmt.Fprintln(out, "                                         List available catalog extensions")
	fmt.Fprintln(out, "  enable <path>                          Enable extension")
	fmt.Fprintln(out, "  disable <path>                         Disable extension")
	fmt.Fprintln(out, "  set <path> [--enabled BOOL] [--trusted BOOL] [--allowlist LIST]")
	fmt.Fprintln(out, "             [--param NAME=VALUE]... [--reset-param NAME]...")
	fmt.Fprintln(out, "Environment:")
	fmt.Fprintln(out, "  CORE_ADDR                              Core gRPC address (default "+config.DefaultCoreAddr+")")
}

var valueFlags = map[string]bool{
	"--pin": true, "--source": true, "--enabled": true, "--trusted": true, "--allowlist": true,
	"--param": true, "--reset-param": true,
}

func splitJSONFlag(args []string) ([]string, bool) {
	clean := make([]string, 0, len(args))
	jsonOut := false
	for i := 0; i < len(args); i++ {
		token := args[i]
		if token == "--json" {
			jsonOut = true
			continue
		}
		clean = append(clean, token)
		if valueFlags[token] && i+1 < len(args) && args[i+1] != "--json" {
			i++
			clean = append(clean, args[i])
		}
	}
	return clean, jsonOut
}

func withExtensionClient(fn func(extensionClient) error) error {
	addr := cliGetenv("CORE_ADDR")
	if addr == "" {
		addr = config.DefaultCoreAddr
	}
	client, closer, err := cliDial(addr)
	if err != nil {
		return err
	}
	defer func() { _ = closer.Close() }()
	return fn(client)
}

func writeCommandError(out io.Writer, err error) int {
	fmt.Fprintf(out, "error: %v\n", err)
	return 1
}

func writeExtensionsUsageError(out io.Writer, message string) int {
	fmt.Fprintln(out, message)
	printExtensionsUsage(out)
	return 2
}

func writeJSONStatus(out io.Writer, value any) error {
	enc := json.NewEncoder(out)
	enc.SetIndent("", "  ")
	return enc.Encode(value)
}

func writeStatusHuman(out io.Writer, st ext.Status, detailed bool) {
	fmt.Fprintf(out, "%s\t%s\t%s\tenabled=%t\ttrusted=%t\n", st.Path, st.Name, st.Version, st.Enabled, st.Trusted)
	if !detailed {
		return
	}
	fmt.Fprintf(out, "description: %s\ntype: %s\tapiVersion: %d\n", st.Description, st.Type, st.APIVersion)
	fmt.Fprintf(out, "permissions: %s\nevents: %s\nscope.children: %t\n", strings.Join(st.Permissions, ","), strings.Join(st.Events, ","), st.Scope.Children)
	fmt.Fprintf(out, "httpAllowlist: %s\n", strings.Join(st.HTTPAllowlist, ","))
	for _, p := range st.Params {
		effective := "-"
		if p.HasEffective {
			effective = fmt.Sprintf("%v", p.Effective)
		}
		value := "-"
		if p.HasValue {
			value = fmt.Sprintf("%v", p.Value)
		}
		fmt.Fprintf(out, "param %s\ttype=%s\trequired=%t\tvalue=%s\teffective=%s\tdescription=%s\n",
			p.Name, p.Type, p.Required, value, effective, p.Description)
	}
	if st.Revision != nil {
		fmt.Fprintf(out, "revision\tcontentHash=%s\tsourceKind=%s\tsource=%s\tlocation=%s\tpin=%s\n",
			st.Revision.ContentHash, st.Revision.SourceKind, st.Revision.Source, st.Revision.Location, st.Revision.Pin)
	}
	if st.Error != "" {
		fmt.Fprintf(out, "error: %s\n", st.Error)
	}
}

func outputStatus(out io.Writer, st ext.Status, jsonOut bool, detailed bool) int {
	if jsonOut {
		if err := writeJSONStatus(out, st); err != nil {
			return writeCommandError(out, err)
		}
		return 0
	}
	writeStatusHuman(out, st, detailed)
	return 0
}

func runExtensions(raw []string, out io.Writer) int {
	args, jsonOut := splitJSONFlag(raw)
	if len(args) == 0 {
		printExtensionsUsage(out)
		return 2
	}
	switch args[0] {
	case "help", "-h", "--help":
		printExtensionsUsage(out)
		return 0
	case "list":
		return runExtensionsList(args[1:], out, jsonOut)
	case "status":
		return runExtensionsStatus(args[1:], out, jsonOut)
	case "install":
		return runExtensionsInstall(args[1:], out, jsonOut, false)
	case "update":
		return runExtensionsInstall(args[1:], out, jsonOut, true)
	case "catalog":
		return runExtensionsCatalog(args[1:], out, jsonOut)
	case "enable":
		return runExtensionsToggle(args[1:], out, jsonOut, true)
	case "disable":
		return runExtensionsToggle(args[1:], out, jsonOut, false)
	case "set":
		return runExtensionsSet(args[1:], out, jsonOut)
	default:
		return writeExtensionsUsageError(out, "unknown extensions command: "+args[0])
	}
}

func runExtensionsList(args []string, out io.Writer, jsonOut bool) int {
	if len(args) != 0 {
		return writeExtensionsUsageError(out, "list takes no arguments")
	}
	var statuses []ext.Status
	err := withExtensionClient(func(client extensionClient) error {
		var err error
		statuses, err = client.ListExtensions(cliContext())
		return err
	})
	if err != nil {
		return writeCommandError(out, err)
	}
	if jsonOut {
		if statuses == nil {
			statuses = []ext.Status{}
		}
		if err := writeJSONStatus(out, statuses); err != nil {
			return writeCommandError(out, err)
		}
		return 0
	}
	for _, st := range statuses {
		writeStatusHuman(out, st, false)
	}
	return 0
}

func runExtensionsStatus(args []string, out io.Writer, jsonOut bool) int {
	if len(args) != 1 {
		return writeExtensionsUsageError(out, "status requires <path>")
	}
	var status ext.Status
	err := withExtensionClient(func(client extensionClient) error {
		var err error
		status, err = client.GetExtension(cliContext(), args[0])
		return err
	})
	if err != nil {
		return writeCommandError(out, err)
	}
	return outputStatus(out, status, jsonOut, true)
}

func runExtensionsInstall(args []string, out io.Writer, jsonOut bool, update bool) int {
	path, location, source, pin, err := parseInstallArgs(args)
	if err != nil {
		return writeExtensionsUsageError(out, err.Error())
	}
	var status ext.Status
	callErr := withExtensionClient(func(client extensionClient) error {
		req := ext.InstallRequest{Path: path, SourceKind: source, Location: location, Pin: pin}
		var err error
		if update {
			status, err = client.UpdateExtension(cliContext(), req)
		} else {
			status, err = client.InstallExtension(cliContext(), req)
		}
		return err
	})
	if callErr != nil {
		return writeCommandError(out, callErr)
	}
	return outputStatus(out, status, jsonOut, false)
}

func parseInstallArgs(args []string) (path, location, source, pin string, err error) {
	source = ext.SourceLocal
	var positional []string
	for i := 0; i < len(args); i++ {
		token := args[i]
		switch {
		case token == "--pin":
			if i+1 >= len(args) {
				return "", "", "", "", fmt.Errorf("missing value for --pin")
			}
			i++
			pin = args[i]
		case token == "--source":
			if i+1 >= len(args) {
				return "", "", "", "", fmt.Errorf("missing value for --source")
			}
			i++
			source = args[i]
			if source != ext.SourceLocal && source != ext.SourceNative && source != ext.SourceCommunity {
				return "", "", "", "", fmt.Errorf("invalid source %q", source)
			}
		case strings.HasPrefix(token, "--"):
			return "", "", "", "", fmt.Errorf("unknown option %s", token)
		default:
			positional = append(positional, token)
		}
	}
	if len(positional) != 2 {
		return "", "", "", "", fmt.Errorf("expected <path> <location>")
	}
	return positional[0], positional[1], source, pin, nil
}

func parseCatalogArgs(args []string) (source, pin string, err error) {
	for i := 0; i < len(args); i++ {
		token := args[i]
		switch token {
		case "--source":
			if i+1 >= len(args) {
				return "", "", fmt.Errorf("missing value for --source")
			}
			i++
			source = args[i]
		case "--pin":
			if i+1 >= len(args) {
				return "", "", fmt.Errorf("missing value for --pin")
			}
			i++
			pin = args[i]
		default:
			return "", "", fmt.Errorf("unknown option %s", token)
		}
	}
	if source != ext.SourceNative && source != ext.SourceCommunity {
		return "", "", fmt.Errorf("catalog requires --source native|community")
	}
	if pin == "" {
		return "", "", fmt.Errorf("catalog requires --pin")
	}
	return source, pin, nil
}

func writeCatalogHuman(out io.Writer, entries []ext.CatalogEntry) {
	for _, entry := range entries {
		if entry.Error != "" {
			fmt.Fprintf(out, "%s\t%s\t%s\terror=%s\n", entry.Path, entry.Name, entry.Version, entry.Error)
			continue
		}
		fmt.Fprintf(out, "%s\t%s\t%s\ttype=%s\tapiVersion=%d\n", entry.Path, entry.Name, entry.Version, entry.Type, entry.APIVersion)
	}
}

func runExtensionsCatalog(args []string, out io.Writer, jsonOut bool) int {
	source, pin, err := parseCatalogArgs(args)
	if err != nil {
		return writeExtensionsUsageError(out, err.Error())
	}
	var entries []ext.CatalogEntry
	callErr := withExtensionClient(func(client extensionClient) error {
		var err error
		entries, err = client.ListCatalogExtensions(cliContext(), source, pin)
		return err
	})
	if callErr != nil {
		return writeCommandError(out, callErr)
	}
	if jsonOut {
		if entries == nil {
			entries = []ext.CatalogEntry{}
		}
		if err := writeJSONStatus(out, entries); err != nil {
			return writeCommandError(out, err)
		}
		return 0
	}
	writeCatalogHuman(out, entries)
	return 0
}

func runExtensionsToggle(args []string, out io.Writer, jsonOut bool, enabled bool) int {
	if len(args) != 1 {
		return writeExtensionsUsageError(out, "enable/disable requires <path>")
	}
	var status ext.Status
	err := withExtensionClient(func(client extensionClient) error {
		var err error
		status, err = client.SetExtensionConfig(cliContext(), args[0], ext.ConfigPatch{Enabled: &enabled})
		return err
	})
	if err != nil {
		return writeCommandError(out, err)
	}
	return outputStatus(out, status, jsonOut, false)
}

type paramOperation struct {
	name  string
	raw   string
	reset bool
}

type setOptions struct {
	path       string
	enabled    *bool
	trusted    *bool
	allowlist  *[]string
	operations []paramOperation
}

func parseSetArgs(args []string) (setOptions, error) {
	var opts setOptions
	positional := 0
	for i := 0; i < len(args); i++ {
		token := args[i]
		switch token {
		case "--enabled", "--trusted":
			if i+1 >= len(args) {
				return opts, fmt.Errorf("missing value for %s", token)
			}
			i++
			value, err := strconv.ParseBool(args[i])
			if err != nil {
				return opts, fmt.Errorf("invalid boolean for %s: %q", token, args[i])
			}
			if token == "--enabled" {
				opts.enabled = &value
			} else {
				opts.trusted = &value
			}
		case "--allowlist":
			if i+1 >= len(args) {
				return opts, fmt.Errorf("missing value for --allowlist")
			}
			i++
			raw := args[i]
			entries := []string{}
			if raw != "" {
				for _, part := range strings.Split(raw, ",") {
					entries = append(entries, strings.TrimSpace(part))
				}
			}
			opts.allowlist = &entries
		case "--param", "--reset-param":
			if i+1 >= len(args) {
				return opts, fmt.Errorf("missing value for %s", token)
			}
			i++
			if token == "--reset-param" {
				if args[i] == "" {
					return opts, fmt.Errorf("empty parameter name")
				}
				opts.operations = append(opts.operations, paramOperation{name: args[i], reset: true})
				continue
			}
			name, raw, found := strings.Cut(args[i], "=")
			if !found || name == "" {
				return opts, fmt.Errorf("invalid --param %q: expected NAME=VALUE", args[i])
			}
			opts.operations = append(opts.operations, paramOperation{name: name, raw: raw})
		default:
			if strings.HasPrefix(token, "--") {
				return opts, fmt.Errorf("unknown option %s", token)
			}
			if positional > 0 {
				return opts, fmt.Errorf("unexpected argument %q", token)
			}
			opts.path = token
			positional++
		}
	}
	if positional != 1 {
		return opts, fmt.Errorf("set requires <path>")
	}
	return opts, nil
}

func runExtensionsSet(args []string, out io.Writer, jsonOut bool) int {
	opts, err := parseSetArgs(args)
	if err != nil {
		return writeExtensionsUsageError(out, err.Error())
	}
	var status ext.Status
	callErr := withExtensionClient(func(client extensionClient) error {
		patch := ext.ConfigPatch{Enabled: opts.enabled, Trusted: opts.trusted, Allowlist: opts.allowlist}
		if len(opts.operations) > 0 {
			current, err := client.GetExtension(cliContext(), opts.path)
			if err != nil {
				return err
			}
			types := make(map[string]ext.ParamType, len(current.Params))
			for _, p := range current.Params {
				types[p.Name] = p.Type
			}
			patch.Params = make(map[string]ext.ParamPatch, len(opts.operations))
			for _, op := range opts.operations {
				if op.reset {
					if _, ok := types[op.name]; !ok {
						return fmt.Errorf("unknown parameter %q", op.name)
					}
					patch.Params[op.name] = ext.ParamPatch{Reset: true}
					continue
				}
				ptype, ok := types[op.name]
				if !ok {
					return fmt.Errorf("unknown parameter %q", op.name)
				}
				value, err := parseParamValue(ptype, op.raw)
				if err != nil {
					return fmt.Errorf("parameter %q: %w", op.name, err)
				}
				patch.Params[op.name] = ext.ParamPatch{Value: value}
			}
		}
		var err error
		status, err = client.SetExtensionConfig(cliContext(), opts.path, patch)
		return err
	})
	if callErr != nil {
		return writeCommandError(out, callErr)
	}
	return outputStatus(out, status, jsonOut, false)
}

func parseParamValue(ptype ext.ParamType, raw string) (any, error) {
	switch ptype {
	case ext.ParamString:
		return raw, nil
	case ext.ParamInteger:
		value, err := strconv.ParseInt(raw, 10, 64)
		if err != nil {
			return nil, fmt.Errorf("expected integer")
		}
		return value, nil
	case ext.ParamNumber:
		value, err := strconv.ParseFloat(raw, 64)
		if err != nil {
			return nil, fmt.Errorf("expected number")
		}
		return value, nil
	case ext.ParamBoolean:
		value, err := strconv.ParseBool(raw)
		if err != nil {
			return nil, fmt.Errorf("expected boolean")
		}
		return value, nil
	default:
		return nil, fmt.Errorf("unsupported parameter type %q", ptype)
	}
}
