package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	natsserver "github.com/nats-io/nats-server/v2/server"
	"github.com/nats-io/nats.go"
)

// gateway is the app as main wires it, on ephemeral ports: the embedded server, the gateway's
// own connection and the HTTP handler under test.
type gateway struct {
	ns   *natsserver.Server
	http *httptest.Server
}

func startGateway(t *testing.T, native bool) *gateway {
	t.Helper()
	ns, err := natsserver.NewServer(newServerOptions("127.0.0.1", -1, 0, native))
	if err != nil {
		t.Fatal(err)
	}
	go ns.Start()
	if !ns.ReadyForConnections(5 * time.Second) {
		t.Fatal("NATS server not ready")
	}
	t.Cleanup(ns.Shutdown)

	nc, err := nats.Connect(ns.ClientURL())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(nc.Close)

	tracker := newTopicStats()
	if _, err := nc.Subscribe(">", func(m *nats.Msg) { tracker.record(m.Subject) }); err != nil {
		t.Fatal(err)
	}

	var proxy http.Handler
	if native {
		p, err := newNativeProxy(ns.WebsocketURL())
		if err != nil {
			t.Fatal(err)
		}
		proxy = p
	}
	hs := httptest.NewServer(newGatewayHandler(nc, tracker, time.Now(), proxy, defaultNativePath))
	t.Cleanup(hs.Close)
	return &gateway{ns: ns, http: hs}
}

func (g *gateway) wsURL(path string) string {
	return "ws" + strings.TrimPrefix(g.http.URL, "http") + path
}

func (g *gateway) native(t *testing.T, opts ...nats.Option) *nats.Conn {
	t.Helper()
	nc, err := nats.Connect(g.wsURL(defaultNativePath), opts...)
	if err != nil {
		t.Fatalf("native connect: %v", err)
	}
	t.Cleanup(nc.Close)
	return nc
}

func (g *gateway) overlay(t *testing.T, topic string) *websocket.Conn {
	t.Helper()
	c, _, err := websocket.DefaultDialer.Dial(g.wsURL("/"+topic), nil)
	if err != nil {
		t.Fatalf("overlay dial: %v", err)
	}
	t.Cleanup(func() { c.Close() })
	return c
}

// subscribed waits until subject has n subscriptions (the gateway's own ">" observer is one);
// an overlay's is made after its upgrade.
func (g *gateway) subscribed(t *testing.T, subject string, n int) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		sz, err := g.ns.Subsz(&natsserver.SubszOptions{Subscriptions: true, Test: subject})
		if err != nil {
			t.Fatal(err)
		}
		if sz.Total >= n {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("fewer than %d subscriptions on %q", n, subject)
}

func readOverlay(t *testing.T, c *websocket.Conn) string {
	t.Helper()
	c.SetReadDeadline(time.Now().Add(2 * time.Second))
	_, b, err := c.ReadMessage()
	if err != nil {
		t.Fatalf("overlay read: %v", err)
	}
	return string(b)
}

func TestNativeAndOverlayExchange(t *testing.T) {
	g := startGateway(t, true)
	nc := g.native(t)
	sub, err := nc.SubscribeSync("a-topic")
	if err != nil {
		t.Fatal(err)
	}
	nc.Flush()
	ov := g.overlay(t, "a-topic")
	g.subscribed(t, "a-topic", 3) // observer, native, overlay

	if err := ov.WriteMessage(websocket.TextMessage, []byte("from-overlay")); err != nil {
		t.Fatal(err)
	}
	m, err := sub.NextMsg(2 * time.Second)
	if err != nil {
		t.Fatalf("native did not get the overlay's message: %v", err)
	}
	if string(m.Data) != "from-overlay" {
		t.Fatalf("native got %q", m.Data)
	}
	if got := readOverlay(t, ov); got != "from-overlay" { // the overlay hears its own publish
		t.Fatalf("overlay got %q", got)
	}

	if err := nc.Publish("a-topic", []byte("from-native")); err != nil {
		t.Fatal(err)
	}
	if got := readOverlay(t, ov); got != "from-native" {
		t.Fatalf("overlay got %q, want from-native", got)
	}
}

func TestNativeRequestReply(t *testing.T) {
	g := startGateway(t, true)
	responder := g.native(t)
	responder.Subscribe("svc.echo", func(m *nats.Msg) { m.Respond(append([]byte("echo:"), m.Data...)) })
	responder.Flush()

	r, err := g.native(t).Request("svc.echo", []byte("hi"), 2*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	if string(r.Data) != "echo:hi" {
		t.Fatalf("got %q", r.Data)
	}
}

func TestPostReachesNativeSubscriber(t *testing.T) {
	g := startGateway(t, true)
	nc := g.native(t)
	sub, _ := nc.SubscribeSync("posted")
	nc.Flush()

	resp, err := http.Post(g.http.URL+"/posted", "text/plain", strings.NewReader("body"))
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("POST status %d", resp.StatusCode)
	}
	m, err := sub.NextMsg(2 * time.Second)
	if err != nil || string(m.Data) != "body" {
		t.Fatalf("native got %v, %v", m, err)
	}
}

func TestStatusCountsNativeTraffic(t *testing.T) {
	g := startGateway(t, true)
	nc := g.native(t)
	nc.Publish("counted", []byte("1"))
	nc.Publish("counted", []byte("2"))
	nc.Flush()

	var status statusResponse
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		req, _ := http.NewRequest("QUERY", g.http.URL+"/status", nil)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		json.NewDecoder(resp.Body).Decode(&status)
		resp.Body.Close()
		if len(status.Topics) == 1 && status.Topics[0].MessageCount == 2 {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("status = %+v, want counted ×2", status.Topics)
}

// A native client's CONNECT carries its name and credentials; the old 256-byte control line
// refused one with a long name.
func TestLongConnectFits(t *testing.T) {
	g := startGateway(t, true)
	nc := g.native(t, nats.Name(strings.Repeat("x", 1000)))
	if err := nc.Flush(); err != nil {
		t.Fatal(err)
	}
}

// nats-server takes X-Forwarded-For only as a single IP (and then only for its log lines), so
// the proxy sends one: the last hop. The path is the server's root whatever the gateway's is.
func TestNativeProxyRequest(t *testing.T) {
	got := make(chan *http.Request, 1)
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { got <- r }))
	defer upstream.Close()
	proxy, err := newNativeProxy("ws" + strings.TrimPrefix(upstream.URL, "http"))
	if err != nil {
		t.Fatal(err)
	}

	r := httptest.NewRequest("GET", defaultNativePath, nil)
	r.RemoteAddr = "127.0.0.1:4242"
	r.Header.Set("X-Forwarded-For", "198.51.100.1, 203.0.113.7")
	proxy.ServeHTTP(httptest.NewRecorder(), r)

	out := <-got
	if xff := out.Header.Values("X-Forwarded-For"); len(xff) != 1 || xff[0] != "203.0.113.7" {
		t.Errorf("X-Forwarded-For = %q, want [203.0.113.7]", xff)
	}
	if out.URL.Path != "/" {
		t.Errorf("path = %q, want /", out.URL.Path)
	}
}

func TestNativeDisabled(t *testing.T) {
	g := startGateway(t, false)
	if _, err := nats.Connect(g.wsURL(defaultNativePath)); err == nil {
		t.Fatal("native connected with native disabled")
	}
	resp, err := http.Get(g.http.URL + defaultNativePath)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("status %d, want 400 (not a topic)", resp.StatusCode)
	}
}

func TestOverlayUnchangedBesideNative(t *testing.T) {
	g := startGateway(t, true)
	a, b := g.overlay(t, "chat"), g.overlay(t, "chat")
	g.subscribed(t, "chat", 3)                            // observer, two overlays
	a.WriteMessage(websocket.TextMessage, []byte("ping")) // swallowed, as before
	a.WriteMessage(websocket.TextMessage, []byte("hello"))
	if got := readOverlay(t, b); got != "hello" {
		t.Fatalf("got %q", got)
	}
}

func TestValidateNativePath(t *testing.T) {
	for p, ok := range map[string]bool{
		"/native/ws":    true,
		"/a/b/c":        true,
		"/native":       false, // a topic
		"/native/":      false, // still the topic "native"
		"native/ws":     false,
		"/x/leafnode":   false,
		"/x/mqtt":       false,
		"/$nats":        true, // $ is not a topic character
		"/default/ws/":  true,
		"/a-topic.ws/x": true,
	} {
		if err := validateNativePath(p); (err == nil) != ok {
			t.Errorf("validateNativePath(%q) = %v, want ok=%v", p, err, ok)
		}
	}
}

func TestClientIP(t *testing.T) {
	for _, tc := range []struct {
		xff  []string
		want string
	}{
		{nil, "192.0.2.9"},
		{[]string{"203.0.113.7"}, "203.0.113.7"},
		{[]string{"198.51.100.1, 203.0.113.7"}, "203.0.113.7"},
		{[]string{"198.51.100.1", "203.0.113.7"}, "203.0.113.7"},
		{[]string{"not-an-ip"}, "192.0.2.9"},
	} {
		r := httptest.NewRequest("GET", "/native/ws", nil)
		r.RemoteAddr = "192.0.2.9:4242"
		for _, v := range tc.xff {
			r.Header.Add("X-Forwarded-For", v)
		}
		if got := clientIP(r); got != tc.want {
			t.Errorf("clientIP(%v) = %q, want %q", tc.xff, got, tc.want)
		}
	}
}
