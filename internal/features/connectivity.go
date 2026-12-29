// SPDX-License-Identifier: MIT
package features

import (
	"context"
	"net/http"
	"os/exec"
	"time"
)

func ping(ctx context.Context, host string) bool {
	ctx, cancel := context.WithTimeout(ctx, 6*time.Second)
	defer cancel()
	return exec.CommandContext(ctx, "ping", "-c2", "-W2", host).Run() == nil
}

func httpsOK(ctx context.Context) bool {
	ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodHead, "https://www.qq.com", nil)
	if err != nil {
		return false
	}
	resp, err := (&http.Client{}).Do(req)
	if err != nil {
		return false
	}
	defer resp.Body.Close()
	return resp.StatusCode < 500
}
