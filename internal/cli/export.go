package cli

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/rhuss/aprofile/internal/export"
)

// newExportCmd builds `aprofile export <target>` (spec 008, FR-008): it prints
// the document the automatic run would send for that target, for any target
// name, configured or not, and nothing else (the output is pipeable).
func newExportCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "export <target>",
		Short: "Print the export document for a target (what a sync would send it)",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runExport(cmd, args[0])
		},
	}
}

func runExport(cmd *cobra.Command, target string) error {
	a, err := newApp(cmd)
	if err != nil {
		return err
	}
	return runExportWith(a, target)
}

// runExportWith is the testable core: build the document from the profile store
// (never the registry) and write it to the command's standard output.
func runExportWith(a *app, target string) error {
	doc, err := export.Build(a.store, a.set, a.paths, target)
	if err != nil {
		return err
	}
	data, err := export.Marshal(doc)
	if err != nil {
		return err
	}
	_, err = fmt.Fprint(a.out, string(data))
	return err
}
