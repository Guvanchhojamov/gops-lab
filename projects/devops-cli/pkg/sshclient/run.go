package sshclient

import (
	"context"
	"fmt"
	"golang.org/x/crypto/ssh"
	"net"
	"os"
)

// RunCommand Executes single host and runds cmd with context timeout
func RunCommand(ctx context.Context, target Target, keyPath, cmd string) HostResult {
	signer, err := loadSigner(keyPath)
	if err != nil {
		return HostResult{Err: err}
	}
	return runWithSigner(ctx, signer, target, cmd)
}

func loadSigner(keyPath string) (ssh.Signer, error) {
	keyBytes, err := os.ReadFile(keyPath)
	if err != nil {
		return nil, fmt.Errorf("failed to read key file: %w", err)
	}

	signer, err := ssh.ParsePrivateKey(keyBytes)
	if err != nil {
		return nil, fmt.Errorf("failed to parse private key: %w", err)
	}
	return signer, nil
}

func runWithSigner(ctx context.Context, signer ssh.Signer, target Target, cmd string) HostResult {
	// 2. Configure ssh.ClientConfig
	sshConfig := &ssh.ClientConfig{
		User: target.User,
		Auth: []ssh.AuthMethod{
			ssh.PublicKeys(signer),
		},
		HostKeyCallback: ssh.InsecureIgnoreHostKey(), // not for production.
	}
	// 3. Dial the TCP connection with context.
	var d net.Dialer
	rawConn, err := d.DialContext(ctx, "tcp", target.Addr)
	if err != nil {
		return HostResult{Host: target.Addr, Err: fmt.Errorf("tcp dial failed %w", err)}
	}
	sshConn, chans, reqs, err := ssh.NewClientConn(rawConn, target.Addr, sshConfig)
	if err != nil {
		return HostResult{Host: target.Addr, Err: fmt.Errorf("ssh client connection failed %w", err)}
	}
	client := ssh.NewClient(sshConn, chans, reqs)
	defer client.Close()

	// 4. Create a new session (client.NewSession())
	session, err := client.NewSession()
	if err != nil {
		return HostResult{Host: target.Addr, Err: fmt.Errorf("failed to create session: %w", err)}
	}
	defer session.Close()

	// 5. Capture stdout and stderr into a buffer.
	var outputBuff safeBuffer
	session.Stdout = &outputBuff
	session.Stderr = &outputBuff

	// Run command

	done := make(chan error, 1)
	go func() {
		done <- session.Run(cmd)
	}()

	select {
	case <-ctx.Done():
		_ = session.Signal(ssh.SIGTERM)
		return HostResult{
			Host:   target.Addr,
			Output: outputBuff.String(),
			Err:    fmt.Errorf("session terminated by timeout: %w", ctx.Err()),
		}
	case err = <-done:
		return HostResult{
			Host:   target.Addr,
			Output: outputBuff.String(),
			Err:    err,
		}
	}
}
