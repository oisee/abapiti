package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/oisee/abapiti/hir/abap"
	"github.com/oisee/abapiti/tsfront"
	"github.com/oisee/abapiti/tsfront/overrides"
	"github.com/spf13/cobra"
)

// emit-abap is TS-HA for any TypeScript project: the tsgo checker and the
// lowering of tsfront, the HIR verifier and the HIR ABAP backend, all in this
// binary. It is the Node-free counterpart of emit-go and of the legacy
// "compile ts", which parses through node.
func newEmitABAPCmd() *cobra.Command {
	cmd := &cobra.Command{Use: "emit-abap --tsconfig FILE [flags] file...", Short: "Lower a TypeScript project and emit ABAP classes and interfaces (no Node)", Args: cobra.MinimumNArgs(1), RunE: runEmitABAP}
	f := cmd.Flags()
	f.String("tsconfig", "tsconfig.json", "Project tsconfig; files are relative to its directory")
	f.String("externs", "", "Extern module JSON configuration")
	f.StringP("output", "o", "out/abap", "Directory for the generated objects")
	f.Bool("trap-on-failure", false, "Emit unsupported bodies as source-located traps and write lowering evidence")
	f.String("overrides", "none", "Source-pinned overrides: none or registry")
	f.String("reachability", "", "Generic workload coverage manifest; unexecuted bodies become traps")
	f.Bool("assume-int", false, "Calculate TypeScript number as int8 instead of binary64 f")
	f.Bool("allow-long-lines", false, "Write output with lines over 255 characters instead of failing")
	return cmd
}
func init() { rootCmd.AddCommand(newEmitABAPCmd()) }

// lowerProject reads the lowering flags emit-go and emit-abap share into
// options and lowers the selected files of the tsconfig project.
func lowerProject(cmd *cobra.Command, files []string, options *tsfront.LowerOptions) (*tsfront.RegistryLowering, error) {
	f := cmd.Flags()
	config, _ := f.GetString("tsconfig")
	config, err := filepath.Abs(config)
	if err != nil {
		return nil, err
	}
	externFile, _ := f.GetString("externs")
	if options.Externs, err = tsfront.ReadExterns(externFile); err != nil {
		return nil, err
	}
	registry, err := overrides.New()
	mode, _ := f.GetString("overrides")
	switch mode {
	case "none":
	case "registry":
		registry, err = tsfront.RegistryOverrides()
	default:
		return nil, fmt.Errorf("--overrides: use none or registry")
	}
	if err != nil {
		return nil, err
	}
	var coverage *tsfront.Reachability
	if path, _ := f.GetString("reachability"); path != "" {
		data, err := os.ReadFile(path)
		if err != nil {
			return nil, err
		}
		if coverage, err = tsfront.ParseReachability(data, nil); err != nil {
			return nil, err
		}
		if len(coverage.Inputs) > 0 || coverage.UpstreamPin != "" {
			return nil, fmt.Errorf("--reachability takes a generic workload manifest (no upstreamPin, no inputs)")
		}
	}
	options.TrapOnFailure, _ = f.GetBool("trap-on-failure")
	return tsfront.LowerProjectWithOptions(config, files, registry, coverage, *options)
}

func runEmitABAP(cmd *cobra.Command, args []string) error {
	assumeInt, _ := cmd.Flags().GetBool("assume-int")
	r, err := lowerProject(cmd, args, &tsfront.LowerOptions{AssumeOnlyIntegerCalculations: assumeInt})
	if err != nil {
		return err
	}
	out, _ := cmd.Flags().GetString("output")
	if trap, _ := cmd.Flags().GetBool("trap-on-failure"); trap {
		if err := writeEvidence(filepath.Join(out, "evidence"), r); err != nil {
			return err
		}
	}
	if err := r.Err(); err != nil {
		return err
	}
	emitted, names, err := r.Emit()
	if err != nil {
		return err
	}
	if err := writeSources(out, emitted); err != nil {
		return err
	}
	sourceMap, err := abap.SourceMap(r.Prog, names)
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(out, "names.json"), sourceMap, 0644); err != nil {
		return err
	}
	intfs := 0
	for name := range emitted {
		if strings.HasSuffix(name, ".intf.abap") {
			intfs++
		}
	}
	fmt.Fprintf(os.Stderr, "ABAP emitted: %d objects (%d classes, %d interfaces) -> %s\n", len(emitted), len(emitted)-intfs, intfs, out)
	return reportGenerated(cmd, emitted)
}
