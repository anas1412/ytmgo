package gui

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"os/exec"
	"strings"
)

const (
	KindOffline     = "offline"
	KindTimeout     = "timeout"
	KindUnavailable = "unavailable"
	KindMissingTool = "missing-tool"
	KindOther       = "other"
)

type Problem struct {
	Kind   string `json:"kind"`
	Detail string `json:"detail"`
}

func (p *Problem) Error() string {
	b, _ := json.Marshal(p)
	return string(b)
}

func problem(err error) error {
	if err == nil {
		return nil
	}
	return &Problem{Kind: kindOf(err), Detail: err.Error()}
}

func kindOf(err error) string {
	var dns *net.DNSError
	var op *net.OpError
	var timeout interface{ Timeout() bool }
	switch {
	case errors.Is(err, exec.ErrNotFound):
		return KindMissingTool
	case errors.Is(err, context.DeadlineExceeded),
		errors.As(err, &timeout) && timeout.Timeout():
		return KindTimeout
	case errors.As(err, &dns), errors.As(err, &op):
		return KindOffline
	}

	msg := strings.ToLower(err.Error())
	has := func(words ...string) bool {
		for _, w := range words {
			if strings.Contains(msg, w) {
				return true
			}
		}
		return false
	}
	switch {
	case has("video unavailable", "private video", "sign in to confirm your age",
		"not available in your country", "has been removed", "copyright"):
		return KindUnavailable
	case has("timed out", "timeout"):
		return KindTimeout
	case has("name resolution", "no such host", "dial tcp", "getaddrinfo",
		"network is unreachable", "unable to download webpage", "failed to resolve"):
		return KindOffline
	case has("executable file not found"):
		return KindMissingTool
	}
	return KindOther
}
