// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package web

import (
	"fmt"
	"net/http"
	"net/http/httputil"
	"net/url"
)

// newProxy forwards a request to the original Java service exactly as
// it arrived: method, request target, headers and body. Operations stay
// on Java until they are converted, so everything this App does not
// answer itself goes there.
func newProxy(upstream string) (http.Handler, error) {
	target, err := url.Parse(upstream)
	if err != nil || target.Scheme == "" || target.Host == "" {
		return nil, fmt.Errorf("web: upstream %q is not an absolute URL", upstream)
	}
	if target.Path != "" && target.Path != "/" {
		return nil, fmt.Errorf("web: not implemented: an upstream with a path prefix (%s)", upstream)
	}
	return &httputil.ReverseProxy{
		Rewrite: func(r *httputil.ProxyRequest) {
			// Keep the request target byte for byte: the inbound URL is
			// copied, and only scheme and host change. The Host header
			// stays the client's, as a transparent proxy leaves it.
			r.Out.URL.Scheme = target.Scheme
			r.Out.URL.Host = target.Host
			r.Out.Host = r.In.Host
			// ReverseProxy drops query parameters it cannot parse; the
			// Java service must see the query as the client sent it.
			r.Out.URL.RawQuery = r.In.URL.RawQuery
			// Rewrite strips the forwarding headers of the inbound
			// request; keep the ones the client sent.
			for _, h := range []string{"Forwarded", "X-Forwarded-For", "X-Forwarded-Host", "X-Forwarded-Proto"} {
				if v, ok := r.In.Header[h]; ok {
					r.Out.Header[h] = v
				}
			}
		},
		ErrorHandler: func(w http.ResponseWriter, r *http.Request, err error) {
			http.Error(w, "jago: the Java service that owns this operation is not reachable: "+err.Error(), http.StatusBadGateway)
		},
	}, nil
}
