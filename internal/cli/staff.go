package cli

import (
	"fmt"

	"github.com/spf13/cobra"
)

// staffUpdateCmd is `update` in the staff edition. It parses nothing: the staff binary's updater owns the flags.
func (a *App) staffUpdateCmd() *cobra.Command {
	return &cobra.Command{
		Use:                "update",
		Short:              "Update ca to the latest staff release",
		DisableFlagParsing: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			if code := a.StaffUpdate(cmd.Context(), args); code != 0 {
				return exitStatus(code)
			}
			return nil
		},
	}
}

// opsCmd lists `ops` in the staff edition's help. The staff binary handles `ops` before this tree sees it, so
// running this command means it was not the first argument.
func (a *App) opsCmd() *cobra.Command {
	return &cobra.Command{
		Use:                "ops",
		Short:              "Staff commands for the platform",
		DisableFlagParsing: true,
		RunE: func(*cobra.Command, []string) error {
			return usageErr(fmt.Errorf("ops must be the first argument: %s ops <command>", a.exe()))
		},
	}
}
