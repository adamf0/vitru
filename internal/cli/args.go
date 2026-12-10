package cli

import (
	"fmt"
	"strings"
)

// Options holds parsed flags and key=value pairs from the command line.
// Supports --flag=val, --flag val, -h, and bare key=val (e.g. attribute=nama:string,kode:string).
type Options struct {
	Command            string
	Arch               string
	HTTP               string
	Project            string
	Dir                string
	Module             string
	CreateDomain       string
	CreateRepo         string
	CreatePresentation string
	CreateEvent        string
	CreateUsecase      string
	Domain             string
	Attribute          string
	Init               string
	UsecaseType        string
	Out                string
	Port               string
	Addr               string
	Preview            bool
	Apply              bool
	UpdateCRUD         bool
	Swagger            bool
	PrintConfig        bool
	Force              bool
	Help               bool
	Status             bool
}

func ParseArgs(args []string) (Options, error) {
	var opts Options
	opts.Dir = "."

	for i := 0; i < len(args); i++ {
		arg := args[i]

		if arg == "-h" || arg == "--help" || arg == "help" {
			opts.Help = true
			continue
		}
		if arg == "--status" || arg == "status" {
			opts.Status = true
			continue
		}
		if arg == "--force" || arg == "-f" {
			opts.Force = true
			continue
		}
		if arg == "--preview" {
			opts.Preview = true
			continue
		}
		if arg == "--apply" {
			opts.Apply = true
			continue
		}
		if arg == "--update-crud" {
			opts.UpdateCRUD = true
			continue
		}
		if arg == "--swagger" {
			opts.Swagger = true
			continue
		}
		if arg == "--print-config" {
			opts.PrintConfig = true
			continue
		}

		// Bare subcommand like "init"
		if !strings.HasPrefix(arg, "-") && !strings.Contains(arg, "=") {
			if opts.Command == "" {
				opts.Command = strings.ToLower(arg)
				continue
			}
			return opts, fmt.Errorf("unexpected argument: %q", arg)
		}

		key, val, hasEq := splitKeyVal(arg)
		normKey := strings.ToLower(strings.TrimLeft(key, "-"))

		if !hasEq {
			if i+1 >= len(args) {
				return opts, fmt.Errorf("flag %s requires a value", key)
			}
			i++
			val = args[i]
		}

		switch normKey {
		case "arch":
			opts.Arch = val
		case "http", "framework":
			opts.HTTP = val
		case "project":
			opts.Project = val
		case "dir":
			opts.Dir = val
		case "module", "mod":
			opts.Module = val
		case "create-domain":
			opts.CreateDomain = val
		case "create-repo":
			opts.CreateRepo = val
		case "create-presentation", "presentation":
			opts.CreatePresentation = val
		case "create-event":
			opts.CreateEvent = val
		case "create-usecase", "create-application":
			opts.CreateUsecase = val
		case "domain":
			opts.Domain = val
		case "attribute", "attributes", "attr":
			opts.Attribute = val
		case "init":
			opts.Init = val
		case "type":
			opts.UsecaseType = val
		case "out", "output":
			opts.Out = val
		case "port", "p":
			opts.Port = val
		case "addr", "host":
			opts.Addr = val
		default:
			return opts, fmt.Errorf("unknown flag: %s", key)
		}
	}

	return opts, nil
}

func splitKeyVal(arg string) (key, val string, hasEq bool) {
	if idx := strings.IndexByte(arg, '='); idx >= 0 {
		return arg[:idx], arg[idx+1:], true
	}
	return arg, "", false
}
