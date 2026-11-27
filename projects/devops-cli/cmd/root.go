package cmd

import (
	"fmt"
	"os"

	"github.com/spf13/cobra"
)

var Verbose bool
var rootCmd = &cobra.Command{
	Use:   "devops-cli",
	Short: "devops-cli is a unified infrastructure automation tool",
	Long:  "devops-cli built with Cobra to perform environment audits, log cleanups, and infrastructure maintenance routines",
	Run: func(cmd *cobra.Command, args []string) {
		fmt.Println("Welcome to devops-cli. Run -- help to see available commands")
	},
}

func init() {
	rootCmd.PersistentFlags().BoolVarP(&Verbose, "verbose", "v", false, "enable verbose output")
}

func Execute() {
	if err := rootCmd.Execute(); err != nil {
		fmt.Println(err)
		os.Exit(1)
	}
}
