package cmd

import (
	"encoding/json"
	"fmt"

	"github.com/spf13/cobra"
)

var (
	shortFlag  bool
	outputFlag string
)

type VersionInfo struct {
	Versoin   string `json:"version"`
	GitCommit string `json:"git_commit"`
	BuildDate string `json:"build_date"`
}

var versionCmd = &cobra.Command{
	Use:   "version",
	Short: "Print cli version information",
	Long:  "Display version details including Git commit hash and build date.",
	Run: func(cmd *cobra.Command, args []string) {
		info := VersionInfo{
			Versoin:   "v1.0.0",
			GitCommit: "dev",
			BuildDate: "2026-08-06",
		}

		// handle shordflag output
		if shortFlag {
			fmt.Println(info.Versoin)
			return
		}

		if outputFlag == "json" {
			data, err := json.MarshalIndent(info, "", " ")
			if err != nil {
				fmt.Printf("Error marshaling json: %v", err)
				return
			}
			fmt.Println(string(data))
			return
		}

		fmt.Printf("devops-cli version %s (commit: %s, built: %s)\n", info.Versoin, info.GitCommit, info.BuildDate)

	},
}

func init() {
	rootCmd.AddCommand(versionCmd)
	versionCmd.Flags().BoolVarP(&shortFlag, "short", "s", false, "print short version string")
	versionCmd.Flags().StringVarP(&outputFlag, "output", "o", "text", "output format (text|json)")
}
