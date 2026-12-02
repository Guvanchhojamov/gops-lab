package cmd

import (
	"context"
	"fmt"
	"github.com/Guvanchhojamov/gops-lab/projects/devops-cli/pkg/sshclient"
	"github.com/spf13/cobra"
	"os"
	"path/filepath"
	"strings"
	"time"
)

var (
	sshHost    string
	sshCmd     string
	sshKey     string
	sshTimeOut time.Duration
)

var sshCmdGroup = &cobra.Command{
	Use:   "ssh",
	Short: "Execute commands over SSH",
}

var sshExecCmd = &cobra.Command{
	Use:   "exec",
	Short: "Exectute remote command on target host",
	RunE: func(cmd *cobra.Command, args []string) error {
		user, addr, err := parseHostTarget(sshHost)
		if err != nil {
			return err
		}

		ctx, cancel := context.WithTimeout(context.Background(), sshTimeOut)
		defer cancel()
		res := sshclient.RunCommand(ctx, user, addr, sshKey, sshCmd)
		if res.Err != nil {
			fmt.Printf("[%s] [ERROR] %v]\n", res.Host, res.Err)
			if res.Output != "" {
				fmt.Printf("[%s] [Output] %v\n]", res.Host, res.Output)
			}
			return res.Err
		}
		fmt.Printf("[%s] [Output] %v\n", res.Host, res.Output)
		return nil
	},
}

func parseHostTarget(target string) (user, addr string, err error) {
	parts := strings.Split(target, "@")
	if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
		return "", "", fmt.Errorf("invalid target host format: %s", target)
	}
	addr = parts[1]
	if !strings.Contains(addr, ":") {
		addr += ":22"
	}
	return parts[0], addr, nil
}

func init() {
	home, _ := os.UserHomeDir()
	defaultSSHKEY := filepath.Join(home, ".ssh", "id_rsa")
	sshExecCmd.Flags().StringVarP(&sshHost, "host", "t", "", "Target host (user@host:port)")
	sshExecCmd.Flags().StringVar(&sshCmd, "cmd", "uptime", "Command to execute")
	sshExecCmd.Flags().StringVarP(&sshKey, "key", "k", defaultSSHKEY, "Path to Private SSH Key")
	sshExecCmd.Flags().DurationVar(&sshTimeOut, "timeout", 10*time.Second, "Execution timeout")
	_ = sshExecCmd.MarkFlagRequired("host")

	sshCmdGroup.AddCommand(sshExecCmd)
	rootCmd.AddCommand(sshCmdGroup)
}
