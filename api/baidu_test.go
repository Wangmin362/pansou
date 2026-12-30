package api

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestBaiduUI(t *testing.T) {
	for _, tc := range []struct {
		path string
		code int
	}{
		{"/", http.StatusOK},
		{"/api/health", http.StatusNotFound},
		{"/search?kw=+", http.StatusBadRequest},
		{"/search?kw=test&src=tg&res=all&cloud_types=quark&channels=fake&ext=invalid", http.StatusOK},
		{"/search?kw=test&deep=1", http.StatusOK},
	} {
		t.Run(tc.path, func(t *testing.T) {
			called := false
			handler := BaiduUI(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				called = true
				q := r.URL.Query()
				if r.URL.Path != "/api/search" || q.Get("kw") != "test" || q.Get("res") != "merge" || q.Get("cloud_types") != "baidu" {
					t.Fatalf("unexpected request: %v", r.URL)
				}
				if strings.Contains(tc.path, "deep=1") {
					if q.Get("ext") != `{"tg_deep":true}` {
						t.Fatal("missing deep option")
					}
					q.Del("ext")
				}
				if len(q) != 3 {
					t.Fatalf("unexpected parameters: %v", q)
				}
				w.WriteHeader(http.StatusOK)
			}))
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, httptest.NewRequest("GET", "http://127.0.0.1:8890"+tc.path, nil))
			if rec.Code != tc.code || called != strings.HasPrefix(tc.path, "/search?kw=test") {
				t.Fatalf("unexpected status %d or API call %t", rec.Code, called)
			}
			if tc.path == "/" && !strings.Contains(rec.Body.String(), "pansou.baidu") {
				t.Fatal("history key changed")
			}
		})
	}
}

func TestBaiduUIRejectsForeignSearch(t *testing.T) {
	handler := BaiduUI(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		t.Fatal("unexpected API request")
	}))
	for _, host := range []string{"untrusted.invalid", "localhost:8890"} {
		req := httptest.NewRequest("GET", "http://"+host+"/search?kw=test", nil)
		if host == "localhost:8890" {
			req.Header.Set("Sec-Fetch-Site", "cross-site")
		}
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusForbidden {
			t.Fatalf("got %d", rec.Code)
		}
	}
}
