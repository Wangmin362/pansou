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

type concurrentPlugin struct{ *BaseAsyncPlugin }

func (p concurrentPlugin) Search(kw string, ext map[string]interface{}) ([]model.SearchResult, error) {
	out, err := p.AsyncSearchWithResult(kw, func(_ *http.Client, word string, args map[string]interface{}) ([]model.SearchResult, error) {
		if _, exists := args["_pansou_cache_key"]; exists {
			return nil, errors.New("internal key exposed")
		}
		args["seen"] = word
		return []model.SearchResult{{UniqueID: word}}, nil
	}, p.MainCacheKey, ext)
	return out.Results, err
}

func TestConcurrentSearchKeys(t *testing.T) {
	p := concurrentPlugin{NewBaseAsyncPlugin(t.Name(), 1)}
	p.SetMainCacheUpdater(func(key string, results []model.SearchResult, _ time.Duration, _ bool, word string) error {
		if len(results) != 1 || key != "key-"+word || results[0].UniqueID != word {
			t.Errorf("wrong cache update: key=%q word=%q", key, word)
		}
		return nil
	})
	ext := map[string]interface{}{"refresh": true}
	done := make(chan bool, 2)
	for _, word := range []string{"first", "second"} {
		t.Cleanup(func() { apiResponseCache.Delete(p.Name() + ":" + word) })
		go func() {
			results, err := SearchForRequest(p, word, "key-"+word, ext)
			done <- err == nil && len(results) == 1 && results[0].UniqueID == word
		}()
	}
	for range 2 {
		if !<-done {
			t.Error("incorrect concurrent result")
		}
	}
	if len(ext) != 1 || p.MainCacheKey != "" {
		t.Error("request modified shared state")
	}
}
