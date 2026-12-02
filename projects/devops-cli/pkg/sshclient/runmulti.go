package sshclient

import (
	"context"
	"fmt"
	"sync"
)

func RunMultiple(ctx context.Context, targets []Target, keyPath, cmd string) ([]HostResult, error) {
	n := len(targets)
	signer, err := loadSigner(keyPath)
	if err != nil {
		return nil, fmt.Errorf("failed to load ssh signer: %w", err)
	}
	hostResults := make(chan HostResult, n)
	wg := &sync.WaitGroup{}
	wg.Add(n)

	for _, t := range targets {
		go func(target Target) {
			defer wg.Done()
			hostResults <- runWithSigner(ctx, signer, target, cmd)
		}(t)
	}

	wg.Wait()
	close(hostResults)

	result := make([]HostResult, 0, n)
	for r := range hostResults {
		result = append(result, r)
	}
	return result, nil
}
