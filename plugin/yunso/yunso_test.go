package yunso

import (
	"io"
	"net/http"
	"strings"
	"testing"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (fn roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) {
	return fn(req)
}

func TestPublicBaiduSearch(t *testing.T) {
	client := &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
		query := req.URL.Query()
		if req.Method != http.MethodGet || query.Get("wd") != "测试 & #1" {
			t.Errorf("unexpected request %s %s", req.Method, req.URL)
		}
		body := `{"code":0,"data":"<div class='layui-card sr-card' data-qid='1'><a onclick='open_sid(this)' url='https://pan.baidu.com/s/example?pwd=abcd'>测试 &amp; #1</a></div>"}`
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(body))}, nil
	})}
	p := NewYunsoAsyncPlugin()
	items, err := p.doSearch(client, "测试 & #1", nil)
	if err != nil || len(items) != 1 || len(items[0].Links) != 1 {
		t.Fatalf("expected one deduplicated result, got %#v, %v", items, err)
	}
	link := items[0].Links[0]
	if link.Type != "baidu" || link.Password != "abcd" || link.URL != "https://pan.baidu.com/s/example?pwd=abcd" {
		t.Fatalf("incorrect share link: %#v", link)
	}
}
