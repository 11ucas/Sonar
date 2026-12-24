package provider

import (
	"context"
	"errors"
	"testing"
)

type execCapabilityProvider struct {
	FileProvider
	id string
}

func (p execCapabilityProvider) HostID() HostID { return HostID(p.id) }
func (p execCapabilityProvider) Kind() string   { return "fake" }

func (p execCapabilityProvider) Exec(context.Context, string, string, ExecOptions) (ExecResult, error) {
	return ExecResult{ExitCode: 0}, nil
}

type nonExecCapabilityProvider struct {
	FileProvider
	id string
}

func (p nonExecCapabilityProvider) HostID() HostID { return HostID(p.id) }
func (p nonExecCapabilityProvider) Kind() string   { return "daemon" }

func TestExecutorForOptionalCapability(t *testing.T) {
	if _, err := ExecutorFor(nil); !errors.Is(err, ErrUnsupported) {
		t.Fatalf("nil provider err = %v, want ErrUnsupported", err)
	}
	if _, err := ExecutorFor(nonExecCapabilityProvider{id: "daemon-1"}); !errors.Is(err, ErrUnsupported) {
		t.Fatalf("non-exec provider err = %v, want ErrUnsupported", err)
	}
	executor, err := ExecutorFor(execCapabilityProvider{id: "local"})
	if err != nil {
		t.Fatalf("executor provider err = %v", err)
	}
	res, err := executor.Exec(context.Background(), "/tmp", "echo hi", ExecOptions{})
	if err != nil || res.ExitCode != 0 {
		t.Fatalf("Exec = %+v, %v", res, err)
	}
}
