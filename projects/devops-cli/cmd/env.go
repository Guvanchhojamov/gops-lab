package cmd

import (
	"fmt"
	"os"

	"github.com/spf13/cobra"
)

var (
	envTarget string
	requiredEnvs []string
)

var envCmd = &cobra.Command{
	Use: "env",
	Short: "Manage and inspect environment setting",
	Long: "Partent command for managing environment variables, configurations and env healthcheck",
}

var envCheckCmd = &cobra.Command{
	Use:"check",
	Short: "Audit required environment variables",
	Long: "Check if a spesific list of envirionment variables exposed in the current shell context",
	RunE: func(cmd *cobra.Command, args []string) error {

		if Verbose {
			fmt.Printf("[DEBUG] Auditing envirionment for the target %s\n", envTarget)
		}
		if len(requiredEnvs) == 0 {
			fmt.Println("No required environment specified. Use -r or --required")
			return nil
		}
		missingCount:=0
		fmt.Printf("Auditing env variables [%s]\n", envTarget)
		fmt.Println("-------------")

		for _,envVar:=range requiredEnvs {
			val:=os.Getenv(envVar)
			if val == "" {
				fmt.Printf("MISSING: %s\n", envVar)
				missingCount++
			}else {
				if Verbose {
					fmt.Printf("[OK]   %s = %s\n", envVar, val)
				}else{
					fmt.Printf("[OK] %s\n", envVar)
				}
			}
		}
		if missingCount > 0 {
			return fmt.Errorf("audit failed: %d required environment variable(s) missing", missingCount)
		}
		fmt.Println("All required environment variables are set!")
		return nil
	},
}

func init(){
	rootCmd.AddCommand(envCmd)
	envCmd.AddCommand(envCheckCmd)
	envCheckCmd.Flags().StringVarP(&envTarget, "target", "t", "dev", "Target environment (dev|staging|prod)")
	envCheckCmd.Flags().StringSliceVarP(&requiredEnvs, "required", "r", []string{}, "Comma-separated list of required environment variables")
}
