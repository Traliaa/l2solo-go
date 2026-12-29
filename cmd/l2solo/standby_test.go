package main

import (
	"context"
	"errors"
	"testing"
	"testing/synctest"
	"time"
)

func TestRetryTakeover(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		start := time.Now()
		attempts := 0
		retryTakeover(t.Context(), func() error {
			attempts++
			if attempts > 301 {
				t.Fatal("retried after clean shutdown")
			}
			if attempts == 301 {
				return nil
			}
			if attempts%5 == 0 {
				return context.DeadlineExceeded
			}
			return errManagerActive
		})
		if attempts != 301 || time.Since(start) != 10*time.Minute {
			t.Fatalf("attempts=%d elapsed=%v", attempts, time.Since(start))
		}
	})
}

func TestStandbyStopsOnHandoff(t *testing.T) {
	attempts := 0
	retryTakeover(t.Context(), func() error {
		attempts++
		if attempts > 1 {
			t.Fatal("retried after passing control to the next standby")
		}
		return errors.Join(errHandedOff, context.DeadlineExceeded)
	})
	if attempts != 1 {
		t.Fatal(attempts)
	}
}

func TestCancelPendingTakeover(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		start := time.Now()
		attempts := 0
		go retryTakeover(ctx, func() error {
			attempts++
			return errManagerActive
		})
		synctest.Wait()
		cancel()
		synctest.Wait()
		if attempts != 1 || time.Since(start) != 0 {
			t.Fatalf("attempts=%d elapsed=%v", attempts, time.Since(start))
		}
	})
}
