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
	sshHosts   []string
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
		targets := make([]sshclient.Target, 0, len(sshHosts))
		for _, host := range sshHosts {
			user, addr, err := parseHostTarget(host)
			if err != nil {
				return err
			}
			targets = append(targets, sshclient.Target{User: user, Addr: addr})
		}
		ctx, cancel := context.WithTimeout(context.Background(), sshTimeOut)
		defer cancel()

		results, err := sshclient.RunMultiple(ctx, targets, sshKey, sshCmd)
		if err != nil {
			return err
		}

		var failedCount int

		for _, res := range results {
			if res.Err != nil {
				failedCount++
				fmt.Printf("[%s] [ERROR] %v \n", res.Host, res.Err)
				if res.Output != "" {
					fmt.Printf("[%s] [FAILED-OUTPUT] %s\n", res.Host, res.Output)
				}
				continue
			}
			fmt.Printf("[%s] [OUTPUT] %s\n", res.Host, res.Output)
		}

		fmt.Printf("%d/%d hosts failed\n", failedCount, len(targets))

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
	sshExecCmd.Flags().StringSliceVar(&sshHosts, "hosts", nil,
		"Target hosts (\"user1@host1:port, user2@host2:port,...\")")
	sshExecCmd.Flags().StringVar(&sshCmd, "cmd", "uptime", "Command to execute")
	sshExecCmd.Flags().StringVarP(&sshKey, "key", "k", defaultSSHKEY, "Path to Private SSH Key")
	sshExecCmd.Flags().DurationVar(&sshTimeOut, "timeout", 10*time.Second, "Execution timeout")
	_ = sshExecCmd.MarkFlagRequired("host")

	sshCmdGroup.AddCommand(sshExecCmd)
	rootCmd.AddCommand(sshCmdGroup)
}
