package sshclient

import (
	"bytes"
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

type Target struct {
	User, Addr string
}
