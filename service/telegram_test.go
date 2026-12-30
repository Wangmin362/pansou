package service

import (
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"testing"
)

type telegramTransport func(*http.Request) (*http.Response, error)

func (fn telegramTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	return fn(r)
}

func TestTelegramPagination(t *testing.T) {
	for _, tc := range []struct {
		name    string
		deep    bool
		cursors []string
		pages   int
		hits    int
		fail    bool
	}{
		{"first page", false, []string{"100"}, 1, 1, false},
		{"bounded", true, []string{"100", "90", "80"}, 3, 3, false},
		{"repeated cursor", true, []string{"100", "100"}, 2, 2, false},
		{"invalid cursor", true, []string{"10&amp;q=other"}, 1, 1, false},
		{"partial results", true, []string{"100"}, 2, 1, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			n := 0
			client := &http.Client{Transport: telegramTransport(func(r *http.Request) (*http.Response, error) {
				q := r.URL.Query()
				if r.URL.Host != "t.me" || r.URL.Path != "/s/example" || q.Get("q") != "片名 & #1" || n >= tc.pages {
					t.Fatalf("unexpected request %s", r.URL)
				}
				if n > 0 && q.Get("before") != tc.cursors[n-1] {
					t.Fatalf("wrong cursor %v", q)
				}
				n++
				if tc.fail && n == tc.pages {
					return &http.Response{StatusCode: 429, Body: http.NoBody}, nil
				}
				card := func(id int) string {
					return fmt.Sprintf(`<div class="tgme_widget_message_wrap">
						<div class="tgme_widget_message" data-post="example/%[1]d">
						<div class="tgme_widget_message_text">📺 剧集：<br>片名 &amp; #1<br>测试</div>
						<a class="tgme_widget_message_inline_button" href="https://pan.baidu.com/s/link%[1]d?pwd=abcd">百度网盘</a>
						<a class="tgme_widget_message_date"><time datetime="2025-05-26T10:00:00Z"></time></a>
						</div></div>`, id)
				}
				html := card(1) + card(n) + `<a class="tme_messages_more" data-before="` + tc.cursors[n-1] + `"></a>`
				return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(html))}, nil
			})}
			search := telegramSearch{client: client, deep: tc.deep}
			hits := search.searchChannel("片名 & #1", "example")
			if n != tc.pages || len(hits) != tc.hits || search.attempted.Load() != 1 || (search.pagesFailed.Load() > 0) != tc.fail {
				t.Fatalf("got %d pages, %d results and %d failures", n, len(hits), search.pagesFailed.Load())
			}
			for i, hit := range hits {
				if hit.MessageID != strconv.Itoa(i+1) || hit.Title != "片名 & #1" || len(hit.Links) != 1 || hit.Links[0].Password != "abcd" {
					t.Fatalf("unexpected message %#v", hit)
				}
			}
		})
	}
}
