package service

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"sync/atomic"
	"time"

	"pansou/model"
	"pansou/util"
)

type telegramSearch struct {
	client      *http.Client
	deep        bool
	attempted   atomic.Int32
	pagesOK     atomic.Int32
	pagesFailed atomic.Int32
}

func (s *telegramSearch) searchChannel(keyword, channel string) []model.SearchResult {
	limit, timeout := 1, 4*time.Second
	if s.deep {
		limit, timeout = 3, 8*time.Second
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()

	s.attempted.Add(1)
	var results []model.SearchResult
	var cursor string
	seen := make(map[string]bool)
	for range limit {
		page, next, err := s.fetchPage(ctx, util.BuildSearchURL(channel, keyword, cursor), channel)
		if err != nil {
			s.pagesFailed.Add(1)
			break // 后续页失败时仍返回前面已找到的结果
		}
		s.pagesOK.Add(1)
		for _, result := range page {
			if !seen[result.UniqueID] {
				seen[result.UniqueID] = true
				results = append(results, result)
			}
		}
		if next == "" || next == cursor {
			break
		}
		cursor = next
	}
	return results
}

func (s *telegramSearch) fetchPage(ctx context.Context, address, channel string) ([]model.SearchResult, string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return nil, "", err
	}
	resp, err := s.client.Do(req)
	if err != nil {
		return nil, "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, "", fmt.Errorf("telegram: %s", resp.Status)
	}
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, "", err
	}
	return util.ParseSearchResults(string(body), channel)
}
