package source

import (
	"context"
	"time"
)

// AggregateResults retains successful candidates even when another catalogue fails.
type AggregateResults struct {
	Candidates []Candidate
	Errors     map[string]error
}

// SearchAll searches concurrently and returns candidates in provider order.
// The buffered replies let cancelled work finish without holding up the caller.
func SearchAll(ctx context.Context, providers []Searcher, q Query, timeout time.Duration) AggregateResults {
	if timeout <= 0 {
		timeout = 10 * time.Second
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	type reply struct {
		index      int
		candidates []Candidate
		err        error
	}
	ch := make(chan reply, len(providers))
	parts := make([][]Candidate, len(providers))
	pending := make([]bool, len(providers))
	res := AggregateResults{Errors: make(map[string]error)}
	count := 0
	for i, p := range providers {
		if p == nil {
			continue
		}
		pending[i] = true
		count++
		go func() {
			candidates, err := p.Search(ctx, q)
			ch <- reply{i, candidates, err}
		}()
	}
	accept := func(r reply) {
		pending[r.index] = false
		count--
		if r.err != nil {
			res.Errors[providers[r.index].Name()] = r.err
		} else {
			parts[r.index] = r.candidates
		}
	}
	for count > 0 {
		select {
		case r := <-ch:
			accept(r)
		case <-ctx.Done():
			// Keep successes already returned at the deadline.
			for {
				select {
				case r := <-ch:
					accept(r)
				default:
					goto cancelled
				}
			}
		cancelled:
			for i, waiting := range pending {
				if waiting {
					res.Errors[providers[i].Name()] = ctx.Err()
				}
			}
			count = 0
		}
	}
	for _, candidates := range parts {
		res.Candidates = append(res.Candidates, candidates...)
	}
	return res
}
