package main

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"

	argentdtl "github.com/solguardlabs/argentdtl/src"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, err.Error())
		os.Exit(1)
	}
}

func run(args []string) error {
	if len(args) == 0 {
		return usage()
	}
	switch args[0] {
	case "--version", "version":
		fmt.Printf("%s %s\n", argentdtl.ProtocolName, argentdtl.Version)
		return nil
	case "--help", "-h", "help":
		return usage()
	case "--list", "list":
		for _, name := range argentdtl.ScenarioNames() {
			fmt.Println(name)
		}
		return nil
	case "scenario":
		if len(args) < 2 {
			return fmt.Errorf("scenario name required")
		}
		state, err := argentdtl.RunScenario(args[1])
		if err != nil {
			return err
		}
		return writeJSON(state, compact(args))
	case "audit":
		if len(args) < 2 {
			return fmt.Errorf("audit scenario name required")
		}
		state, err := argentdtl.RunScenario(args[1])
		if err != nil {
			return err
		}
		payload := map[string]any{
			"scenario":   state.Scenario,
			"invariants": state.Invariants,
			"checks":     state.Checks,
			"supply":     state.Supply,
			"notes":      state.Notes,
		}
		return writeJSON(payload, compact(args))
	case "risk":
		if len(args) < 2 {
			return fmt.Errorf("risk scenario name required")
		}
		state, err := argentdtl.RunScenario(args[1])
		if err != nil {
			return err
		}
		return writeJSON(state.Risk, compact(args))
	case "checkpoint":
		if len(args) < 2 {
			return fmt.Errorf("checkpoint scenario name required")
		}
		state, err := argentdtl.RunScenario(args[1])
		if err != nil {
			return err
		}
		if len(state.Checkpoints) == 0 {
			return fmt.Errorf("scenario produced no checkpoint")
		}
		return writeJSON(state.Checkpoints[len(state.Checkpoints)-1], compact(args))
	default:
		if strings.TrimSpace(args[0]) != "" {
			state, err := argentdtl.RunScenario(args[0])
			if err != nil {
				return err
			}
			return writeJSON(state, compact(args))
		}
		return usage()
	}
}

func compact(args []string) bool {
	for _, arg := range args {
		if arg == "--compact" {
			return true
		}
	}
	return false
}

func writeJSON(value any, compact bool) error {
	encoder := json.NewEncoder(os.Stdout)
	if !compact {
		encoder.SetIndent("", "  ")
	}
	return encoder.Encode(value)
}

func usage() error {
	fmt.Println("ArgentDTL")
	fmt.Println()
	fmt.Println("Usage:")
	fmt.Println("  argentdtl --list")
	fmt.Println("  argentdtl --version")
	fmt.Println("  argentdtl scenario <name> [--compact]")
	fmt.Println("  argentdtl audit <name> [--compact]")
	fmt.Println("  argentdtl risk <name> [--compact]")
	fmt.Println("  argentdtl checkpoint <name> [--compact]")
	fmt.Println()
	fmt.Println("Scenarios:")
	for _, name := range argentdtl.ScenarioNames() {
		fmt.Printf("  %s\n", name)
	}
	return nil
}
