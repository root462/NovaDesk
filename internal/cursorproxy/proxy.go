package cursorproxy

import (
	"bufio"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Proxy is the local HTTP proxy Cursor points at. It intercepts only
// *.cursor.sh CONNECT tunnels, answering local paths itself and tunneling
// every other host untouched.
type Proxy struct {
	ca     *CA
	port   int
	mu     sync.Mutex
	ln     net.Listener
	url    string
	closed bool
	conns  map[net.Conn]struct{}
	certs  map[string]*tls.Certificate
	wg     sync.WaitGroup
}

// NewProxy is a proxy using ca; port 0 selects a free loopback port.
func NewProxy(ca *CA, port int) *Proxy {
	return &Proxy{ca: ca, port: port, conns: map[net.Conn]struct{}{}, certs: map[string]*tls.Certificate{}}
}

// Start binds the proxy on 127.0.0.1 and begins accepting connections.
// A requested port that is busy falls back to a random one.
func (p *Proxy) Start() (string, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.ln != nil {
		return p.url, nil
	}
	ln, err := net.Listen("tcp", "127.0.0.1:"+strconv.Itoa(p.port))
	if err != nil && p.port != 0 {
		ln, err = net.Listen("tcp", "127.0.0.1:0")
	}
	if err != nil {
		return "", err
	}
	p.ln = ln
	p.url = "http://" + ln.Addr().String()
	p.wg.Add(1)
	go p.serve()
	return p.url, nil
}

// URL is the proxy's address, "" while stopped.
func (p *Proxy) URL() string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.url
}

// Port is the bound port, 0 while stopped.
func (p *Proxy) Port() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.ln == nil {
		return 0
	}
	return p.ln.Addr().(*net.TCPAddr).Port
}

// Close stops accepting connections and closes open ones.
func (p *Proxy) Close() error {
	p.mu.Lock()
	if p.closed {
		p.mu.Unlock()
		return nil
	}
	p.closed = true
	ln := p.ln
	p.ln = nil
	p.url = ""
	conns := make([]net.Conn, 0, len(p.conns))
	for c := range p.conns {
		conns = append(conns, c)
	}
	p.mu.Unlock()
	var err error
	if ln != nil {
		err = ln.Close()
	}
	for _, c := range conns {
		c.Close()
	}
	p.wg.Wait()
	return err
}

func (p *Proxy) serve() {
	defer p.wg.Done()
	for {
		conn, err := p.ln.Accept()
		if err != nil {
			p.mu.Lock()
			closed := p.closed
			p.mu.Unlock()
			if closed || errors.Is(err, net.ErrClosed) {
				return
			}
			continue
		}
		p.mu.Lock()
		if p.closed {
			p.mu.Unlock()
			conn.Close()
			return
		}
		p.conns[conn] = struct{}{}
		p.wg.Add(1)
		p.mu.Unlock()
		go func() {
			defer p.wg.Done()
			defer func() {
				p.mu.Lock()
				delete(p.conns, conn)
				p.mu.Unlock()
				conn.Close()
			}()
			p.handleConn(conn)
		}()
	}
}

func (p *Proxy) handleConn(conn net.Conn) {
	br := bufio.NewReader(conn)
	req, err := http.ReadRequest(br)
	if err != nil {
		return
	}
	if req.Method == http.MethodConnect {
		host := HostOnly(req.Host)
		if !IsCursorHost(host) {
			p.tunnel(conn, br, req.Host)
			return
		}
		if _, err := io.WriteString(conn, "HTTP/1.1 200 Connection Established\r\n\r\n"); err != nil {
			return
		}
		bc := &bufferedConn{Conn: conn, r: br}
		tlsConn := tls.Server(bc, &tls.Config{
			MinVersion: tls.VersionTLS12,
			NextProtos: []string{"http/1.1"},
			GetCertificate: func(hello *tls.ClientHelloInfo) (*tls.Certificate, error) {
				name := HostOnly(hello.ServerName)
				if name == "" {
					name = host
				}
				return p.certFor(name)
			},
		})
		if err := tlsConn.Handshake(); err != nil {
			return
		}
		p.serveTLS(tlsConn, host)
		return
	}
	p.servePlain(conn, br, req)
}

func (p *Proxy) serveTLS(conn net.Conn, host string) {
	done := make(chan struct{})
	nc := &notifyConn{Conn: conn, done: done}
	l := &singleConnListener{conn: nc, addr: conn.LocalAddr(), done: done}
	srv := &http.Server{
		Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			p.dispatch(w, r, host)
		}),
		ReadHeaderTimeout: 30 * time.Second,
	}
	_ = srv.Serve(l)
}

func (p *Proxy) servePlain(conn net.Conn, br *bufio.Reader, req *http.Request) {
	host := HostOnly(req.Host)
	if host == "" && req.URL != nil {
		host = HostOnly(req.URL.Host)
	}
	rw := &rawResponseWriter{w: bufio.NewWriter(conn), header: http.Header{}, req: req}
	p.dispatch(rw, req, host)
	rw.finish()
}

// rawResponseWriter answers one plain proxy request on an already-read
// connection and always closes it after the response, so streaming works
// without chunked framing.
type rawResponseWriter struct {
	w        *bufio.Writer
	header   http.Header
	req      *http.Request
	status   int
	wroteHdr bool
}

func (w *rawResponseWriter) Header() http.Header { return w.header }

func (w *rawResponseWriter) WriteHeader(status int) {
	if w.wroteHdr {
		return
	}
	w.wroteHdr = true
	w.status = status
	if w.req.Method == http.MethodHead || status < 200 || status == http.StatusNoContent || status == http.StatusNotModified {
		return
	}
	text := http.StatusText(status)
	if text == "" {
		text = "Status"
	}
	fmt.Fprintf(w.w, "HTTP/1.1 %d %s\r\n", status, text)
	for k, vs := range w.header {
		if strings.EqualFold(k, "Connection") || strings.EqualFold(k, "Transfer-Encoding") {
			continue
		}
		for _, v := range vs {
			fmt.Fprintf(w.w, "%s: %s\r\n", k, v)
		}
	}
	fmt.Fprintf(w.w, "Connection: close\r\n\r\n")
}

func (w *rawResponseWriter) Write(b []byte) (int, error) {
	if !w.wroteHdr {
		w.WriteHeader(http.StatusOK)
	}
	return w.w.Write(b)
}

func (w *rawResponseWriter) Flush() {
	if !w.wroteHdr {
		w.WriteHeader(http.StatusOK)
	}
	w.w.Flush()
}

func (w *rawResponseWriter) finish() {
	if !w.wroteHdr {
		w.WriteHeader(http.StatusOK)
	}
	w.w.Flush()
}

func (p *Proxy) tunnel(client net.Conn, br *bufio.Reader, target string) {
	upstream, err := net.DialTimeout("tcp", target, 15*time.Second)
	if err != nil {
		io.WriteString(client, "HTTP/1.1 502 Bad Gateway\r\n\r\n")
		return
	}
	defer upstream.Close()
	if _, err := io.WriteString(client, "HTTP/1.1 200 Connection Established\r\n\r\n"); err != nil {
		return
	}
	done := make(chan struct{}, 2)
	go func() {
		io.Copy(upstream, &bufferedConn{Conn: client, r: br})
		done <- struct{}{}
	}()
	go func() {
		io.Copy(client, upstream)
		done <- struct{}{}
	}()
	<-done
}

func (p *Proxy) certFor(host string) (*tls.Certificate, error) {
	host = HostOnly(host)
	if !IsCursorHost(host) {
		return nil, fmt.Errorf("refusing to sign a certificate for %q", host)
	}
	p.mu.Lock()
	if c := p.certs[host]; c != nil {
		p.mu.Unlock()
		return c, nil
	}
	p.mu.Unlock()
	c, err := p.ca.leaf(host)
	if err != nil {
		return nil, err
	}
	p.mu.Lock()
	p.certs[host] = c
	p.mu.Unlock()
	return c, nil
}

type bufferedConn struct {
	net.Conn
	r *bufio.Reader
}

func (c *bufferedConn) Read(b []byte) (int, error) { return c.r.Read(b) }

type notifyConn struct {
	net.Conn
	once sync.Once
	done chan struct{}
}

func (c *notifyConn) Close() error {
	c.once.Do(func() { close(c.done) })
	return c.Conn.Close()
}

type singleConnListener struct {
	once sync.Once
	conn net.Conn
	addr net.Addr
	done chan struct{}
}

func (l *singleConnListener) Accept() (net.Conn, error) {
	var c net.Conn
	l.once.Do(func() { c = l.conn })
	if c != nil {
		return c, nil
	}
	<-l.done
	return nil, io.EOF
}

func (l *singleConnListener) Close() error   { return nil }
func (l *singleConnListener) Addr() net.Addr { return l.addr }
