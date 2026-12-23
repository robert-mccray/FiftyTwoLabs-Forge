package runner

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestTimeout(t *testing.T) {
	_, err := Run(context.Background(), "import time; time.sleep(30)", nil, 500*time.Millisecond)
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("expected timeout: %v", err)
	}
}

func TestOutputLimit(t *testing.T) {
	_, err := Run(context.Background(), "print('x' * 2000000)", nil, 5*time.Second)
	if err == nil {
		t.Fatal("oversized output accepted")
	}
}
