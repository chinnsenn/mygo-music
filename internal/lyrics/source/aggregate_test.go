package source

import (
	"context"
	"errors"
	"testing"
	"testing/synctest"
	"time"
)

type aggregateSearcher struct {
	name   string
	search func(context.Context) ([]Candidate, error)
}

func (s aggregateSearcher) Name() string                                { return s.name }
func (s aggregateSearcher) Find(context.Context, Query) (Result, error) { return Result{}, ErrNotFound }
func (s aggregateSearcher) Fetch(context.Context, Candidate) (Result, error) {
	return Result{}, ErrNotFound
}
func (s aggregateSearcher) Search(ctx context.Context, _ Query) ([]Candidate, error) {
	return s.search(ctx)
}

// Concurrent provider completion cannot reorder configured sources or discard partial success.
func TestManualAggregateOrderAndFailures(t *testing.T) {
	failure := errors.New("offline")
	res := SearchAll(context.Background(), []Searcher{
		aggregateSearcher{"first", func(context.Context) ([]Candidate, error) { return []Candidate{{Ref: "first"}}, nil }},
		nil,
		aggregateSearcher{"failed", func(context.Context) ([]Candidate, error) { return nil, failure }},
		aggregateSearcher{"last", func(context.Context) ([]Candidate, error) { return []Candidate{{Ref: "last"}}, nil }},
	}, Query{}, time.Second)
	if len(res.Candidates) != 2 || res.Candidates[0].Ref != "first" || res.Candidates[1].Ref != "last" {
		t.Fatalf("order %+v", res.Candidates)
	}
	if !errors.Is(res.Errors["failed"], failure) {
		t.Fatal("partial failure was lost")
	}
}

// Cancellation returns without waiting for a provider that ignores its context.
func TestManualAggregateCancellation(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		entered, release := make(chan struct{}), make(chan struct{})
		defer close(release)
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		out := make(chan AggregateResults, 1)
		p := aggregateSearcher{"blocked", func(context.Context) ([]Candidate, error) { close(entered); <-release; return nil, nil }}
		go func() { out <- SearchAll(ctx, []Searcher{p}, Query{}, time.Second) }()
		<-entered
		cancel()
		synctest.Wait()
		select {
		case res := <-out:
			if !errors.Is(res.Errors["blocked"], context.Canceled) {
				t.Fatal("cancellation not reported")
			}
		default:
			t.Fatal("cancelled search waits on provider")
		}
	})
}
