package cursorproxy

import (
	"compress/gzip"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"
)

var defaultTransport = &http.Transport{
	Proxy:                 nil,
	ForceAttemptHTTP2:     true,
	MaxIdleConns:          32,
	IdleConnTimeout:       90 * time.Second,
	TLSHandshakeTimeout:   15 * time.Second,
	ExpectContinueTimeout: time.Second,
	ResponseHeaderTimeout: 0,
}

func (p *Proxy) dispatch(w http.ResponseWriter, r *http.Request, host string) {
	if IsCursorHost(host) && IsLocalPath(r.URL.Path) {
		if strings.EqualFold(r.Header.Get("Content-Encoding"), "gzip") {
			if gz, err := gzip.NewReader(r.Body); err == nil {
				r.Body = gz
				r.Header.Del("Content-Encoding")
				r.Header.Del("Content-Length")
				defer gz.Close()
			}
		}
		if h := localHandler(); h != nil {
			h.ServeHTTP(w, r)
			return
		}
		http.Error(w, "cursor local handler not ready", http.StatusServiceUnavailable)
		return
	}
	p.forward(w, r, host)
}

func (p *Proxy) forward(w http.ResponseWriter, r *http.Request, host string) {
	ForwardWith(defaultTransport, w, r, host)
}

// Forward sends a request the local handler declined on to Cursor's real
// backend, preserving streaming in both directions.
func Forward(w http.ResponseWriter, r *http.Request) {
	ForwardWith(defaultTransport, w, r, HostOnly(r.Host))
}

// ForwardWith is Forward using transport; a test supplies a local
// transport so nothing reaches the network.
func ForwardWith(transport http.RoundTripper, w http.ResponseWriter, r *http.Request, host string) {
	out := r.Clone(r.Context())
	out.RequestURI = ""
	if IsCursorHost(host) {
		out.URL.Scheme = "https"
		out.URL.Host = host
	} else if !out.URL.IsAbs() {
		out.URL.Scheme = "http"
		out.URL.Host = host
	}
	if out.Host == "" {
		out.Host = host
	}
	out.Header.Del("Proxy-Connection")
	out.Header.Del("Proxy-Authorization")
	resp, err := transport.RoundTrip(out)
	if err != nil {
		http.Error(w, "upstream request failed", http.StatusBadGateway)
		return
	}
	defer resp.Body.Close()
	copyHeaders(w.Header(), resp.Header)
	w.WriteHeader(resp.StatusCode)
	copyFlushing(w, resp.Body)
}

func copyHeaders(dst, src http.Header) {
	for k, vs := range src {
		switch k {
		case "Connection", "Proxy-Connection", "Keep-Alive", "Proxy-Authenticate",
			"Proxy-Authorization", "Te", "Trailer", "Transfer-Encoding", "Upgrade":
			continue
		}
		for _, v := range vs {
			dst.Add(k, v)
		}
	}
}

var copyBuf sync.Pool

func copyFlushing(w http.ResponseWriter, body io.Reader) {
	var bufp *[]byte
	if v := copyBuf.Get(); v != nil {
		bufp = v.(*[]byte)
	} else {
		b := make([]byte, 32*1024)
		bufp = &b
	}
	defer copyBuf.Put(bufp)
	buf := *bufp
	flusher, _ := w.(http.Flusher)
	for {
		n, err := body.Read(buf)
		if n > 0 {
			if _, werr := w.Write(buf[:n]); werr != nil {
				return
			}
			if flusher != nil {
				flusher.Flush()
			}
		}
		if err != nil {
			return
		}
	}
}
