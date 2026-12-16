package main

import (
	"net/http"
	"sync/atomic"
	"time"

	"github.com/astaxie/beego/logs"
)

func webUIDebugMiddleware(next http.Handler) http.Handler {
	var requests uint64
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/", "/login", "/health":
		default:
			next.ServeHTTP(w, r)
			return
		}

		id := atomic.AddUint64(&requests, 1)
		start := time.Now()
		logs.Info("[web-ui] [received] id=%d method=%q path=%q protocol=%q", id, r.Method, r.URL.Path, r.Proto)
		response := &webUIDebugResponse{ResponseWriter: w}
		defer func() {
			logs.Info("[web-ui] [finished] id=%d status=%d duration=%s canceled=%t",
				id, response.status, time.Since(start).Round(time.Microsecond), r.Context().Err() != nil)
		}()

		next.ServeHTTP(response, r)
		if response.status == 0 {
			response.status = http.StatusOK
		}
	})
}

type webUIDebugResponse struct {
	http.ResponseWriter
	status int
}

func (w *webUIDebugResponse) Unwrap() http.ResponseWriter {
	return w.ResponseWriter
}

func (w *webUIDebugResponse) WriteHeader(status int) {
	if w.status == 0 && (status >= 200 || status == http.StatusSwitchingProtocols) {
		w.status = status
	}
	w.ResponseWriter.WriteHeader(status)
}

func (w *webUIDebugResponse) Write(body []byte) (int, error) {
	if w.status == 0 {
		w.status = http.StatusOK
	}
	return w.ResponseWriter.Write(body)
}
