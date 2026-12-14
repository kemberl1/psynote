package main

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestConnectWithRetry_SucceedsAfterTransientFailures(t *testing.T) {
	calls := 0
	got, err := connectWithRetry(context.Background(), 5, time.Millisecond, func(ctx context.Context) (string, error) {
		calls++
		if calls < 3 {
			return "", errors.New("connection refused")
		}
		return "connected", nil
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got != "connected" {
		t.Fatalf("got %q, want %q", got, "connected")
	}
	if calls != 3 {
		t.Fatalf("calls = %d, want 3", calls)
	}
}

func TestConnectWithRetry_ReturnsLastErrorWhenExhausted(t *testing.T) {
	wantErr := errors.New("db still starting up")
	calls := 0
	_, err := connectWithRetry(context.Background(), 3, time.Millisecond, func(ctx context.Context) (string, error) {
		calls++
		return "", wantErr
	})
	if !errors.Is(err, wantErr) {
		t.Fatalf("err = %v, want %v", err, wantErr)
	}
	if calls != 3 {
		t.Fatalf("calls = %d, want 3", calls)
	}
}

func TestConnectWithRetry_RespectsContextCancel(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	calls := 0
	_, err := connectWithRetry(ctx, 5, time.Second, func(ctx context.Context) (string, error) {
		calls++
		cancel()
		return "", errors.New("transient")
	})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v, want context.Canceled", err)
	}
	if calls != 1 {
		t.Fatalf("calls = %d, want 1", calls)
	}
}
