package cmd

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"time"

	"github.com/spf13/cobra"
)

var (
	cleanPath    string
	maxAgeDays   int
	dryRun       bool
	reportFormat string
)

type CleanUpReport struct {
	TotalFilesScanned int      `json:"total_files_scanned"`
	MatchingFiles     []string `json:"matching_files"`
	TotalBytesFreed   int64    `json:"total_bytes_freed"`
	DryRun            bool     `json:"dry_dun"`
}

var cleanCmd = &cobra.Command{
	Use:   "clean",
	Short: "Clean-up utilities for temporary logs and artifacts",
}

var cleanLongsCmd = &cobra.Command{
	Use:   "logs",
	Short: "Recursively purge log files older than specific treshold.",
	RunE: func(cmd *cobra.Command, args []string) error {
		cutoffTime := time.Now().AddDate(0, 0, -maxAgeDays)

		if Verbose {
			fmt.Printf("[DEBUG] Scanning path: %s\n", cleanPath)
			fmt.Printf("[DEBUG] Max age cutoff: %s (%d days ago)\n", cutoffTime.Format(time.RFC3339), maxAgeDays)
			fmt.Printf("[DEBUG] Dry run mode: %t\n", dryRun)
		}

		report := CleanUpReport{
			MatchingFiles: []string{},
			DryRun:        dryRun,
		}
		err := filepath.WalkDir(cleanPath, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				if Verbose {
					fmt.Printf("[WARN] Skipping path due to error: %s (%v)\n", path, err)
				}
				return nil
			}

			if d.IsDir() {
				return nil
			}

			report.TotalFilesScanned++

			if filepath.Ext(path) == ".log" {
				info, err := d.Info()
				if err != nil {
					return err
				}

				if info.ModTime().Before(cutoffTime) {
					report.MatchingFiles = append(report.MatchingFiles, path)
					report.TotalBytesFreed += info.Size()

					if !dryRun {
						if Verbose {
							fmt.Printf("[DEBUG] Removing file: %s\n", path)
						}
						if removeErr := os.Remove(path); removeErr != nil {
							fmt.Printf("Failed to remove %s: %v\n", path, removeErr)
						}
					}

				}
			}

			return nil
		})

		if err != nil {
			return fmt.Errorf("failed to scan path %s: %w", cleanPath, err)
		}

		if reportFormat == "json" {
			data, _ := json.MarshalIndent(report, "", " ")
			fmt.Println(string(data))
			return nil
		}

		dryRunMp := map[bool]string{
			true:  "Would be freed",
			false: "Freed",
		}

		fmt.Println("Log Cleanup Summary")
		fmt.Println("-------------------")
		fmt.Printf("Files Scanned: %d\n", report.TotalFilesScanned)
		fmt.Printf("Matching Files: %d\n", len(report.MatchingFiles))
		fmt.Printf("!Space %s: %.2f MB (%d bytes)\n",
			dryRunMp[dryRun], float64(report.TotalBytesFreed)/(1024*1024), report.TotalBytesFreed)

		if dryRun && len(report.MatchingFiles) > 0 {
			fmt.Println("\nFiles identified for deletion (Dry Run):")
			for _, file := range report.MatchingFiles {
				fmt.Printf(" - %s\n", file)
			}
			fmt.Println("\nRun with '--dry-run=false' to execute deletion.")
		}

		return nil
	},
}

// TODO: implement clean other types of files.

func init() {
	rootCmd.AddCommand(cleanCmd)
	cleanCmd.AddCommand(cleanLongsCmd)

	cleanLongsCmd.Flags().StringVarP(&cleanPath, "path", "p", "", "Target path to clean (required)")
	cleanLongsCmd.Flags().IntVarP(&maxAgeDays, "max-age-days", "a", 7, "Max file age treshold in days (default 7)")
	cleanLongsCmd.Flags().BoolVar(&dryRun, "dry-run", true, "Sumulate deltion without executing. (Dry Run mode)")
	cleanLongsCmd.Flags().StringVar(&reportFormat, "format", "text", "Output format (text|json)")
}
