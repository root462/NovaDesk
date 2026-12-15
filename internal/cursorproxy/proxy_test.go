package cursorproxy

import (
	"bufio"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func testCA(t *testing.T) *CA {
	t.Helper()
	trustInTest(t, func() bool { return true })
	ca := NewCA(t.TempDir())
	if err := ca.Initialize(); err != nil {
		t.Fatal(err)
	}
	return ca
}

func TestProxyHostAndPathRules(t *testing.T) {
	for host, want := range map[string]bool{
		"api2.cursor.sh": true, "api3.cursor.sh": true, "foo.cursor.sh": true, "API2.CURSOR.SH.": true,
		"cursor.sh": false, "evilcursor.sh": false, "github.com": false, "": false,
	} {
		if got := IsCursorHost(host); got != want {
			t.Errorf("IsCursorHost(%q) = %v, want %v", host, got, want)
		}
	}
	if HostOnly("API2.cursor.sh:443") != "api2.cursor.sh" || HostOnly("[::1]:443") != "::1" {
		t.Error("HostOnly strips port/host wrong")
	}
	for _, p := range []string{
		"/agent.v1.AgentService/RunSSE", "/aiserver.v1.BidiService/BidiAppend",
		"/aiserver.v1.AiService/AvailableModels", "/agent.v1.AgentService/GetUsableModels",
		"/aiserver.v1.AiService/GetServerConfig", "/aiserver.v1.NetworkService/IsConnected",
		"/aiserver.v1.RemoteAgentHostPresenceService/GetSharedTargetRegistrationState",
	} {
		if !IsLocalPath(p) {
			t.Errorf("IsLocalPath(%q) = false", p)
		}
	}
	if IsLocalPath("/auth/login") || IsLocalPath("/other") {
		t.Error("non-local path routed locally")
	}
}

func TestProxyInterceptsCursorHostAndAnswersLocally(t *testing.T) {
	ca := testCA(t)
	old := localHandler()
	t.Cleanup(func() { RegisterLocal(old) })
	RegisterLocal(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintf(w, "local %s %s", r.Host, r.URL.Path)
	}))
	p := NewProxy(ca, 0)
	proxyURL, err := p.Start()
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	pu, _ := url.Parse(proxyURL)
	roots := x509.NewCertPool()
	cert, _, _ := ca.Load()
	roots.AddCert(cert)
	client := &http.Client{
		Timeout: 5 * time.Second,
		Transport: &http.Transport{
			Proxy:             http.ProxyURL(pu),
			TLSClientConfig:   &tls.Config{RootCAs: roots},
			ForceAttemptHTTP2: false,
		},
	}
	resp, err := client.Get("https://api2.cursor.sh/agent.v1.AgentService/GetUsableModels")
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if string(body) != "local api2.cursor.sh /agent.v1.AgentService/GetUsableModels" {
		t.Fatalf("local answer %q", body)
	}
}

func TestProxyTunnelsNonCursorHostsUntouched(t *testing.T) {
	ca := testCA(t)
	p := NewProxy(ca, 0)
	proxyURL, err := p.Start()
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	// HTTPS through CONNECT to a non-Cursor host: the proxy tunnels, never signs.
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, "origin")
	}))
	defer srv.Close()
	pu, _ := url.Parse(proxyURL)
	client := &http.Client{
		Timeout: 5 * time.Second,
		Transport: &http.Transport{
			Proxy:           http.ProxyURL(pu),
			TLSClientConfig: &tls.Config{InsecureSkipVerify: true},
		},
	}
	resp, err := client.Get(srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if string(body) != "origin" {
		t.Fatalf("tunneled body %q", body)
	}
	// Plain HTTP to another host is forwarded, not intercepted.
	plain := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, "plain-origin")
	}))
	defer plain.Close()
	client2 := &http.Client{Timeout: 5 * time.Second, Transport: &http.Transport{Proxy: http.ProxyURL(pu)}}
	resp, err = client2.Get(plain.URL)
	if err != nil {
		t.Fatal(err)
	}
	body, _ = io.ReadAll(resp.Body)
	resp.Body.Close()
	if string(body) != "plain-origin" {
		t.Fatalf("plain body %q", body)
	}
}

func TestProxyTunnelRawEcho(t *testing.T) {
	ca := testCA(t)
	echo, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer echo.Close()
	go func() {
		c, err := echo.Accept()
		if err != nil {
			return
		}
		defer c.Close()
		io.Copy(c, c)
	}()
	p := NewProxy(ca, 0)
	proxyURL, err := p.Start()
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	conn, err := net.Dial("tcp", strings.TrimPrefix(proxyURL, "http://"))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	conn.SetDeadline(time.Now().Add(5 * time.Second))
	fmt.Fprintf(conn, "CONNECT %s HTTP/1.1\r\nHost: %s\r\n\r\n", echo.Addr(), echo.Addr())
	br := bufio.NewReader(conn)
	line, err := br.ReadString('\n')
	if err != nil || !strings.Contains(line, "200") {
		t.Fatalf("CONNECT reply %q err %v", line, err)
	}
	for {
		l, err := br.ReadString('\n')
		if err != nil {
			t.Fatal(err)
		}
		if l == "\r\n" {
			break
		}
	}
	if _, err := conn.Write([]byte("ping")); err != nil {
		t.Fatal(err)
	}
	buf := make([]byte, 4)
	if _, err := io.ReadFull(br, buf); err != nil || string(buf) != "ping" {
		t.Fatalf("echo %q err %v", buf, err)
	}
}

func TestManagerEnableSuspendResumeDisable(t *testing.T) {
	home := t.TempDir()
	setCursorHome(t, home)
	trusted := true
	trustInTest(t, func() bool { return trusted })
	oldInstall := installTrust
	installTrust = func(string, *x509.Certificate) error {
		if !trusted {
			return ErrTrustCanceled
		}
		return nil
	}
	t.Cleanup(func() { installTrust = oldInstall })
	path, _ := SettingsPath()
	os.MkdirAll(filepath.Dir(path), 0o755)
	orig := "{\n  // mine\n  \"http.proxy\": \"http://old:1\",\n  \"http.noProxy\": \"localhost\"\n}\n"
	os.WriteFile(path, []byte(orig), 0o644)
	m := NewManager(DefaultCA())
	if err := m.Enable(); err != nil {
		t.Fatal(err)
	}
	st := m.Status()
	if st.Integration != "enabled" || !st.Running || !m.Wired() {
		t.Fatalf("enabled status %+v", st)
	}
	url1 := st.ProxyURL
	if err := m.Enable(); err != nil || m.URL() != url1 {
		t.Fatalf("second Enable changed proxy: %q err %v", m.URL(), err)
	}
	if err := m.Suspend(); err != nil {
		t.Fatal(err)
	}
	if m.Wired() || m.URL() != "" {
		t.Fatal("Suspend left proxy running")
	}
	body, _ := os.ReadFile(path)
	if !strings.Contains(string(body), `"http.proxy": "http://old:1"`) || !strings.Contains(string(body), `"http.noProxy": "localhost"`) {
		t.Fatalf("Suspend didn't restore settings:\n%s", body)
	}
	if err := m.Resume(); err != nil {
		t.Fatal(err)
	}
	if !m.Wired() || m.URL() != url1 {
		t.Fatalf("Resume didn't re-enable on %q: %q", url1, m.URL())
	}
	if err := m.Disable(); err != nil {
		t.Fatal(err)
	}
	if m.Wired() || m.URL() != "" {
		t.Fatal("Disable left proxy running")
	}
	body, _ = os.ReadFile(path)
	if !strings.Contains(string(body), `"http.proxy": "http://old:1"`) || !strings.Contains(string(body), `"http.noProxy": "localhost"`) {
		t.Fatalf("Disable didn't restore settings:\n%s", body)
	}
	if st := m.Status(); st.Integration != "disabled" {
		t.Fatalf("after Disable: %+v", st)
	}
}

func TestManagerEnableRefusesUntrustedCAToastless(t *testing.T) {
	setCursorHome(t, t.TempDir())
	trusted := false
	trustInTest(t, func() bool { return trusted })
	oldInstall := installTrust
	installTrust = func(string, *x509.Certificate) error {
		if !trusted {
			return ErrTrustCanceled
		}
		return nil
	}
	t.Cleanup(func() { installTrust = oldInstall })
	path, _ := SettingsPath()
	ret, err := mEnable(t)
	if !errors.Is(err, ErrTrustCanceled) {
		t.Fatalf("Enable err = %v, want ErrTrustCanceled", err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("settings written without trust: %v", err)
	}
	if ret.URL() != "" {
		t.Fatal("proxy started without trust")
	}
	trusted = true
	if err := ret.Enable(); err != nil {
		t.Fatal(err)
	}
	defer ret.Disable()
	if !ret.Wired() {
		t.Fatal("not wired after trust")
	}
}

func mEnable(t *testing.T) (*Manager, error) {
	t.Helper()
	m := NewManager(DefaultCA())
	return m, m.Enable()
}
