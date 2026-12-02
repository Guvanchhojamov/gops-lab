package sshclient

import (
	"bytes"
	"context"
	"fmt"
	"golang.org/x/crypto/ssh"
	"net"
	"os"
	"sync"
)

type safeBuffer struct {
	buf bytes.Buffer
	mx  sync.Mutex
}

func (b *safeBuffer) Write(data []byte) (int, error) {
	b.mx.Lock()
	defer b.mx.Unlock()
	return b.buf.Write(data)
}

func (b *safeBuffer) String() string {
	b.mx.Lock()
	defer b.mx.Unlock()
	return b.buf.String()
}

type HostResult struct {
	Host   string
	Output string
	Err    error
}

// RunCommand Executes single host and runds cmd with context timeout
func RunCommand(ctx context.Context, user, addr, keyPath, cmd string) HostResult {
	// 1. Read private Key
	keyBytes, err := os.ReadFile(keyPath)
	if err != nil {
		return HostResult{Err: fmt.Errorf("failed to read key file: %w", err)}
	}
	signer, err := ssh.ParsePrivateKey(keyBytes)
	if err != nil {
		return HostResult{Err: fmt.Errorf("failed to parse private key: %w", err)}
	}
	// 2. Configure ssh.ClientConfig
	sshConfig := &ssh.ClientConfig{
		User: user,
		Auth: []ssh.AuthMethod{
			ssh.PublicKeys(signer),
		},
		HostKeyCallback: ssh.InsecureIgnoreHostKey(), // not for production.
	}
	// 3. Dial the TCP connection with context.
	var d net.Dialer
	rawConn, err := d.DialContext(ctx, "tcp", addr)
	if err != nil {
		return HostResult{Err: fmt.Errorf("tcp dial failed %s: %w", addr, err)}
	}
	sshConn, chans, reqs, err := ssh.NewClientConn(rawConn, addr, sshConfig)
	if err != nil {
		return HostResult{Err: fmt.Errorf("ssh client connection failed %s: %w", addr, err)}
	}
	client := ssh.NewClient(sshConn, chans, reqs)
	defer client.Close()

	// 4. Create a new session (client.NewSession())
	session, err := client.NewSession()
	if err != nil {
		return HostResult{Err: fmt.Errorf("failed to create session: %w", err)}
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
			Host:   addr,
			Output: outputBuff.String(),
			Err:    fmt.Errorf("session terminated by timeout: %w", ctx.Err()),
		}
	case err = <-done:
		return HostResult{
			Host:   addr,
			Output: outputBuff.String(),
			Err:    err,
		}
	}
}
