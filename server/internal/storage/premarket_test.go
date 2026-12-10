package storage

import (
	"context"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestPremarketDurableClaimsAndRetryBoundaries(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.sqlite")
	store, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	now := time.Now()
	var winners atomic.Int32
	var wg sync.WaitGroup
	for i := 0; i < 10; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			ok, err := store.ClaimPremarketRun(ctx, "20261211", now)
			if err != nil {
				t.Error(err)
			}
			if ok {
				winners.Add(1)
			}
		}()
	}
	wg.Wait()
	if winners.Load() != 1 {
		t.Fatalf("claimed %d times", winners.Load())
	}
	run, found, err := store.PremarketRun(ctx, "20261211")
	if err != nil || !found || run.Attempts != 1 {
		t.Fatalf("run %+v %v", run, err)
	}
	run.Status = "sending"
	run.Title = "daily"
	run.UpdatedAt = now
	if err = store.SavePremarketRun(ctx, run); err != nil {
		t.Fatal(err)
	}
	store.Close()
	store, err = Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	if ok, err := store.ClaimPremarketRun(ctx, run.Date, now.Add(time.Hour)); err != nil || ok {
		t.Fatal("restart must not resend an uncertain send")
	}
	for _, state := range []string{"sent", "unknown", "closed", "missed"} {
		run.Status = state
		if err := store.SavePremarketRun(ctx, run); err != nil {
			t.Fatal(err)
		}
		if ok, _ := store.ClaimPremarketRun(ctx, run.Date, now.Add(time.Hour)); ok {
			t.Fatalf("reclaimed %s", state)
		}
	}
	run.Status = "failed"
	_ = store.SavePremarketRun(ctx, run)
	if ok, _ := store.ClaimPremarketRun(ctx, run.Date, now.Add(time.Minute)); ok {
		t.Fatal("retry ignored backoff")
	}
	for i := 2; i <= 4; i++ {
		at := now.Add(time.Duration(i) * 3 * time.Minute)
		if ok, err := store.ClaimPremarketRun(ctx, run.Date, at); err != nil || !ok {
			t.Fatalf("attempt %d %v", i, err)
		}
		run, _, _ = store.PremarketRun(ctx, run.Date)
		run.Status = "failed"
		run.UpdatedAt = at
		_ = store.SavePremarketRun(ctx, run)
	}
	if ok, _ := store.ClaimPremarketRun(ctx, run.Date, now.Add(time.Hour)); ok {
		t.Fatal("retry cap ignored")
	}
}
