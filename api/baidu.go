package api

import (
	_ "embed"
	"net"
	"net/http"
	"net/url"
	"strings"
)

//go:embed baidu.html
var baiduPage []byte

// BaiduUI 复用 API 路由及其认证中间件，仅提供本机页面和百度搜索。
func BaiduUI(router http.Handler) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Content-Security-Policy", "default-src 'none'; script-src 'unsafe-inline'; style-src 'unsafe-inline'; connect-src 'self'; base-uri 'none'; frame-ancestors 'none'; form-action 'none'")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Write(baiduPage)
	})
	mux.HandleFunc("GET /search", func(w http.ResponseWriter, r *http.Request) {
		if site := r.Header.Get("Sec-Fetch-Site"); site != "" && site != "same-origin" && site != "none" {
			http.Error(w, "仅限本机页面访问", http.StatusForbidden)
			return
		}
		query := r.URL.Query()
		kw := strings.TrimSpace(query.Get("kw"))
		if kw == "" {
			http.Error(w, "请输入关键词", http.StatusBadRequest)
			return
		}
		params := url.Values{"kw": {kw}, "cloud_types": {"baidu"}, "res": {"merge"}}
		if query.Get("deep") == "1" {
			params.Set("ext", `{"tg_deep":true}`)
		}
		req := r.Clone(r.Context())
		req.URL = &url.URL{Path: "/api/search", RawQuery: params.Encode()}
		req.RequestURI = req.URL.RequestURI()
		router.ServeHTTP(w, req)
	})
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		host, _, err := net.SplitHostPort(r.Host)
		if err != nil {
			host = r.Host
		}
		if host != "127.0.0.1" && host != "localhost" {
			http.Error(w, "仅限本机地址", http.StatusForbidden)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		mux.ServeHTTP(w, r)
	})
}
