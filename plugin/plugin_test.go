package plugin

import (
	"errors"
	"net/http"
	"sync/atomic"
	"testing"
	"time"

	"pansou/model"
)

func TestAsyncSearchTimeoutKeepsOriginalResult(t *testing.T) {
	previousTimeout := defaultAsyncResponseTimeout
	defaultAsyncResponseTimeout = 10 * time.Millisecond
	t.Cleanup(func() { defaultAsyncResponseTimeout = previousTimeout })

	p := NewBaseAsyncPlugin(t.Name(), 1)
	cacheKey := p.Name() + ":query"
	t.Cleanup(func() { apiResponseCache.Delete(cacheKey) })
	release := make(chan struct{})
	updated := make(chan string, 1)
	var calls atomic.Int32
	search := func(*http.Client, string, map[string]interface{}) ([]model.SearchResult, error) {
		if calls.Add(1) != 1 {
			return nil, errors.New("duplicate search")
		}
		<-release
		return []model.SearchResult{{UniqueID: "original"}}, nil
	}
	p.SetMainCacheUpdater(func(_ string, _ []model.SearchResult, _ time.Duration, _ bool, keyword string) error {
		updated <- keyword
		return nil
	})

	result, err := p.AsyncSearchWithResult("query", search, "main", nil)
	close(release)
	if err != nil || result.IsFinal {
		t.Fatalf("expected a pending result, got %+v, %v", result, err)
	}
	select {
	case keyword := <-updated:
		if keyword != "query" {
			t.Fatalf("unexpected keyword %q", keyword)
		}
	case <-time.After(time.Second):
		t.Fatalf("original result lost after timeout, search calls: %d", calls.Load())
	}

	cached, err := p.AsyncSearchWithResult("query", search, "main", nil)
	if err != nil || !cached.IsFinal || len(cached.Results) != 1 || cached.Results[0].UniqueID != "original" || calls.Load() != 1 {
		t.Fatalf("expected one cached search, got %+v, %v, calls: %d", cached, err, calls.Load())
	}
}
