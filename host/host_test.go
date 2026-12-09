package main

import (
	"bytes"
	"encoding/json"
	"io"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"testing"
	"time"
)

// TestMain doubles as a fake sing-box: when HY2_FAKE_CORE=1 the test binary
// is invoked as `<bin> run -c <config>` and just listens on the inbound port.
func TestMain(m *testing.M) {
	if os.Getenv("HY2_FAKE_CORE") == "1" {
		fakeCore()
		return
	}
	os.Exit(m.Run())
}

func fakeCore() {
	data, err := os.ReadFile(os.Args[3])
	if err != nil {
		os.Exit(2)
	}
	var cfg struct {
		Inbounds []struct {
			Listen string `json:"listen"`
			Port   int    `json:"listen_port"`
		} `json:"inbounds"`
	}
	if json.Unmarshal(data, &cfg) != nil || len(cfg.Inbounds) == 0 {
		os.Exit(3)
	}
	in := cfg.Inbounds[0]
	ln, err := net.Listen("tcp", net.JoinHostPort(in.Listen, strconv.Itoa(in.Port)))
	if err != nil {
		os.Exit(4)
	}
	for {
		c, err := ln.Accept()
		if err != nil {
			return
		}
		c.Close()
	}
}

func TestFrameRoundTrip(t *testing.T) {
	var buf bytes.Buffer
	w := &writer{w: &buf}
	if err := w.sendRaw([]byte(`{"a":1}`)); err != nil {
		t.Fatal(err)
	}
	got, err := readFrame(&buf)
	if err != nil || string(got) != `{"a":1}` {
		t.Fatalf("got %q, %v", got, err)
	}
	if _, err := readFrame(&buf); err != io.EOF {
		t.Fatalf("want EOF, got %v", err)
	}
}

func TestFrameTooLarge(t *testing.T) {
	var buf bytes.Buffer
	w := &writer{w: &buf}
	if err := w.sendRaw(make([]byte, maxOutgoing+1)); err == nil {
		t.Fatal("expected error for oversized outgoing frame")
	}
}

var testListen = Listen{Host: "127.0.0.1", Port: 1080, Username: "u", Password: "p"}

func TestHysteria2Config(t *testing.T) {
	cfg, err := BuildConfig(Profile{
		Type: "hysteria2", Server: "example.com", Port: 443,
		Password: "pw", SNI: "example.com", Obfs: "obfspw", Insecure: true,
	}, testListen)
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(cfg)
	var got struct {
		Inbounds []struct {
			Type, Listen string
			ListenPort   int `json:"listen_port"`
			Users        []struct{ Username, Password string }
		}
		Outbounds []map[string]any
		Route     struct{ Final string }
	}
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatal(err)
	}
	in := got.Inbounds[0]
	if in.Type != "mixed" || in.Listen != "127.0.0.1" || in.ListenPort != 1080 || in.Users[0].Username != "u" {
		t.Fatalf("bad inbound: %+v", in)
	}
	out := got.Outbounds[0]
	if out["type"] != "hysteria2" || out["tag"] != "proxy" || out["password"] != "pw" || out["server_port"] != float64(443) {
		t.Fatalf("bad outbound: %v", out)
	}
	if obfs := out["obfs"].(map[string]any); obfs["type"] != "salamander" || obfs["password"] != "obfspw" {
		t.Fatalf("bad obfs: %v", obfs)
	}
	tls := out["tls"].(map[string]any)
	if tls["server_name"] != "example.com" || tls["insecure"] != true {
		t.Fatalf("bad tls: %v", tls)
	}
	if got.Route.Final != "proxy" {
		t.Fatalf("route.final = %q", got.Route.Final)
	}
}

func TestVlessRealityConfig(t *testing.T) {
	cfg, err := BuildConfig(Profile{
		Type: "vless", Server: "1.2.3.4", Port: 443, UUID: "uuid", Flow: "xtls-rprx-vision",
		Security: "reality", SNI: "www.example.com", PublicKey: "PBK", ShortID: "ab",
	}, testListen)
	if err != nil {
		t.Fatal(err)
	}
	out := cfg["outbounds"].([]any)[0].(map[string]any)
	tls := out["tls"].(map[string]any)
	reality := tls["reality"].(map[string]any)
	if reality["public_key"] != "PBK" || reality["short_id"] != "ab" {
		t.Fatalf("bad reality: %v", reality)
	}
	if utls := tls["utls"].(map[string]any); utls["fingerprint"] != "chrome" {
		t.Fatalf("reality must default to a uTLS fingerprint: %v", utls)
	}
	if out["flow"] != "xtls-rprx-vision" {
		t.Fatalf("flow lost: %v", out)
	}
}

func TestVlessWS(t *testing.T) {
	cfg, err := BuildConfig(Profile{
		Type: "vless", Server: "h", Port: 443, UUID: "u", Security: "tls",
		Transport: "ws", Path: "/p", HostHeader: "cdn.example.com",
	}, testListen)
	if err != nil {
		t.Fatal(err)
	}
	tr := cfg["outbounds"].([]any)[0].(map[string]any)["transport"].(map[string]any)
	if tr["type"] != "ws" || tr["path"] != "/p" || tr["headers"].(map[string]any)["Host"] != "cdn.example.com" {
		t.Fatalf("bad transport: %v", tr)
	}
}

func TestValidation(t *testing.T) {
	bad := []Profile{
		{Type: "hysteria2", Server: "", Port: 443, Password: "x"},
		{Type: "hysteria2", Server: "h", Port: 0, Password: "x"},
		{Type: "hysteria2", Server: "h", Port: 70000, Password: "x"},
		{Type: "hysteria2", Server: "h", Port: 443},
		{Type: "vless", Server: "h", Port: 443},
		{Type: "vless", Server: "h", Port: 443, UUID: "u", Security: "reality"},
		{Type: "vless", Server: "h", Port: 443, UUID: "u", Transport: "grpc"},
		{Type: "ss", Server: "h", Port: 443},
	}
	for i, p := range bad {
		if _, err := BuildConfig(p, testListen); err == nil {
			t.Errorf("case %d: expected validation error for %+v", i, p)
		}
	}
}

func TestCoreLifecycleWithFakeCore(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("fake core test is unix-only")
	}
	runtime.LockOSThread() // Pdeathsig is bound to the forking thread
	defer runtime.UnlockOSThread()

	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("HY2_CORE", exe)
	t.Setenv("HY2_FAKE_CORE", "1")

	c := &Core{}
	defer c.Stop()
	l, err := c.Start(Profile{Type: "hysteria2", Server: "example.com", Port: 443, Password: "pw"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if l.Host != "127.0.0.1" || l.Port == 0 || l.Username == "" || len(l.Password) < 16 {
		t.Fatalf("bad listen info: %+v", l)
	}
	if !c.Running() {
		t.Fatal("expected Running()")
	}

	// The config file must be private and removed on Stop.
	c.mu.Lock()
	dir := c.dir
	c.mu.Unlock()
	st, err := os.Stat(filepath.Join(dir, "config.json"))
	if err != nil || st.Mode().Perm() != 0o600 {
		t.Fatalf("config.json: %v, %v", st, err)
	}

	c.Stop()
	if c.Running() {
		t.Fatal("still running after Stop")
	}
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Fatalf("temp dir not removed: %v", err)
	}
	addr := net.JoinHostPort(l.Host, strconv.Itoa(l.Port))
	deadline := time.Now().Add(2 * time.Second)
	for {
		conn, err := net.DialTimeout("tcp", addr, 100*time.Millisecond)
		if err != nil {
			break
		}
		conn.Close()
		if time.Now().After(deadline) {
			t.Fatal("core port still open after Stop")
		}
		time.Sleep(50 * time.Millisecond)
	}
}

func TestStartFailsWithoutCore(t *testing.T) {
	t.Setenv("HY2_CORE", "/nonexistent/sing-box")
	c := &Core{}
	if _, err := c.Start(Profile{Type: "hysteria2", Server: "h", Port: 443, Password: "x"}, nil); err == nil {
		t.Fatal("expected error")
	}
}

func TestHandleUnknownAndBadProfile(t *testing.T) {
	core := &Core{}
	w := &writer{w: io.Discard}
	if r := handle(request{ID: 1, Cmd: "nope"}, core, w); r["ok"] != false {
		t.Fatalf("unknown cmd: %v", r)
	}
	if r := handle(request{ID: 2, Cmd: "start"}, core, w); r["ok"] != false {
		t.Fatalf("start without profile: %v", r)
	}
	if r := handle(request{ID: 3, Cmd: "ping"}, core, w); r["ok"] != true || r["id"] != 3 {
		t.Fatalf("ping: %v", r)
	}
}
