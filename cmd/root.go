package cmd

import "github.com/spf13/cobra"

// AddCommands registers all subcommands with the root command.
func AddCommands(rootCmd *cobra.Command) {
	rootCmd.AddCommand(analyzeCmd)
	rootCmd.AddCommand(transcodeCmd)
	rootCmd.AddCommand(delugeUploadCmd)
}
