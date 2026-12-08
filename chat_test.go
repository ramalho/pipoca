package main

import (
	"bufio"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
)

func TestHubHistoryCap(t *testing.T) {
	h := NewHub(3)
	for _, s := range []string{"a", "b", "c", "d", "e"} {
		h.Post("u", s)
	}
	got := h.History()
	if len(got) != 3 || got[0].Text != "c" || got[2].Text != "e" {
		t.Fatalf("history = %+v", got)
	}
}

func TestHubFanOutAndUnsubscribe(t *testing.T) {
	h := NewHub(10)
	a, _ := h.Subscribe(0)
	b, _ := h.Subscribe(0)
	h.Post("u", "hi")
	for _, ch := range []chan Message{a, b} {
		select {
		case m := <-ch:
			if m.Text != "hi" {
				t.Fatalf("got %q", m.Text)
			}
		default:
			t.Fatal("subscriber did not receive message")
		}
	}
	h.Unsubscribe(a)
	h.Post("u", "again")
	select {
	case <-a:
		t.Fatal("unsubscribed channel received message")
	default:
	}
	if m := <-b; m.Text != "again" {
		t.Fatalf("got %q", m.Text)
	}
}

func TestHubBacklog(t *testing.T) {
	h := NewHub(10)
	h.Post("u", "1")
	h.Post("u", "2")
	h.Post("u", "3")
	_, backlog := h.Subscribe(1)
	if len(backlog) != 2 || backlog[0].Text != "2" {
		t.Fatalf("backlog = %+v", backlog)
	}
	// An ID from before a server restart replays everything.
	_, backlog = h.Subscribe(99)
	if len(backlog) != 3 {
		t.Fatalf("backlog after restart = %+v", backlog)
	}
}

func TestPostAndStream(t *testing.T) {
	hub := NewHub(10)
	ts := httptest.NewServer(NewServer(hub).Routes())
	defer ts.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, "GET", ts.URL+"/events?after=0", nil)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if ct := resp.Header.Get("Content-Type"); ct != "text/event-stream" {
		t.Fatalf("content-type %q", ct)
	}

	post, _ := http.NewRequest("POST", ts.URL+"/messages",
		strings.NewReader(url.Values{"text": {"<b>hi</b>"}}.Encode()))
	post.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	post.AddCookie(&http.Cookie{Name: cookieName, Value: "alice"})
	pr, err := http.DefaultClient.Do(post)
	if err != nil {
		t.Fatal(err)
	}
	pr.Body.Close()
	if pr.StatusCode != http.StatusNoContent {
		t.Fatalf("post status %d", pr.StatusCode)
	}

	var got []string
	sc := bufio.NewScanner(resp.Body)
	for sc.Scan() {
		line := sc.Text()
		if line == "" {
			break
		}
		got = append(got, line)
	}
	event := strings.Join(got, "\n")
	want := "id: 1\nevent: message\ndata: <div class=\"msg\" id=\"m1\"><span class=\"user\" title=\"alice\">alice</span><span class=\"text\">&lt;b&gt;hi&lt;/b&gt;</span></div>"
	if event != want {
		t.Fatalf("event:\n%s\nwant:\n%s", event, want)
	}
}

func TestChatRequiresUsername(t *testing.T) {
	ts := httptest.NewServer(NewServer(NewHub(10)).Routes())
	defer ts.Close()
	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	}}
	resp, err := client.Get(ts.URL + "/chat")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusSeeOther || resp.Header.Get("Location") != "/" {
		t.Fatalf("status %d location %q", resp.StatusCode, resp.Header.Get("Location"))
	}
}

func TestScreen(t *testing.T) {
	hub := NewHub(10)
	hub.Post("alice", "hello")
	ts := httptest.NewServer(NewServer(hub).Routes())
	defer ts.Close()
	resp, err := http.Get(ts.URL + "/screen")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	page := string(body)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status %d", resp.StatusCode)
	}
	for _, want := range []string{`sse-connect="/events?after=1"`, `id="m1"`, "hello", `src="/qr.png"`} {
		if !strings.Contains(page, want) {
			t.Errorf("page lacks %q", want)
		}
	}
	if strings.Contains(page, "<form") {
		t.Error("screen page has a form")
	}
}

func TestJoinURL(t *testing.T) {
	for _, host := range []string{"192.168.0.5:8080", "chat.lan"} {
		r := httptest.NewRequest("GET", "/screen", nil)
		r.Host = host
		if got, want := joinURL(r), "http://"+host+"/"; got != want {
			t.Errorf("joinURL(%q) = %q, want %q", host, got, want)
		}
	}
	ips := lanIPs()
	if len(ips) == 0 {
		t.Skip("no LAN address")
	}
	r := httptest.NewRequest("GET", "/screen", nil)
	r.Host = "localhost:8080"
	if got, want := joinURL(r), "http://"+ips[0]+":8080/"; got != want {
		t.Errorf("loopback joinURL = %q, want %q", got, want)
	}
}

func TestQRCode(t *testing.T) {
	ts := httptest.NewServer(NewServer(NewHub(10)).Routes())
	defer ts.Close()
	resp, err := http.Get(ts.URL + "/qr.png")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if resp.Header.Get("Content-Type") != "image/png" || !strings.HasPrefix(string(body), "\x89PNG") {
		t.Fatalf("not a PNG: %s %q", resp.Header.Get("Content-Type"), body[:min(8, len(body))])
	}
}
