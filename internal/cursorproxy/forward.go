package cursorproxy

import (
	"bytes"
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

// BufferedResponse is an upstream Cursor response read in full, so the
// caller can inspect it (the plan in stripe_profile, a model list) and merge
// or replace it.
type BufferedResponse struct {
	Status int
	Header http.Header
	Body   []byte
}

// ForwardResponse sends r on to Cursor's real backend and reads the whole
// response, uncompressed (accept-encoding: identity), as BYOK's buffered
// forward does.
func ForwardResponse(r *http.Request) (*BufferedResponse, error) {
	host := HostOnly(r.Host)
	if host == "" && r.URL != nil {
		host = HostOnly(r.URL.Host)
	}
	var body []byte
	if r.Body != nil {
		var err error
		if body, err = io.ReadAll(io.LimitReader(r.Body, 64<<20)); err != nil {
			return nil, err
		}
	}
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
	out.Header.Set("Accept-Encoding", "identity")
	out.Header.Set("Connect-Accept-Encoding", "identity")
	out.Body = io.NopCloser(bytes.NewReader(body))
	out.ContentLength = int64(len(body))
	out.GetBody = func() (io.ReadCloser, error) {
		return io.NopCloser(bytes.NewReader(body)), nil
	}
	resp, err := defaultTransport.RoundTrip(out)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(io.LimitReader(resp.Body, 64<<20))
	if err != nil {
		return nil, err
	}
	return &BufferedResponse{Status: resp.StatusCode, Header: resp.Header.Clone(), Body: b}, nil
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
