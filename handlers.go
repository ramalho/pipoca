package main

import (
	"bytes"
	"embed"
	"fmt"
	"html/template"
	"io/fs"
	"log"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"rsc.io/qr"
)

//go:embed templates/*.html
var templateFS embed.FS

//go:embed static
var staticFS embed.FS

const (
	cookieName  = "pipoca_user"
	maxUserLen  = 8
	maxTextLen  = 500
	heartbeat   = 30 * time.Second
	historySize = 200
)

type Server struct {
	hub  *Hub
	tmpl *template.Template
}

func NewServer(hub *Hub) *Server {
	tmpl := template.Must(template.ParseFS(templateFS, "templates/*.html"))
	return &Server{hub: hub, tmpl: tmpl}
}

func (s *Server) Routes() http.Handler {
	static, err := fs.Sub(staticFS, "static")
	if err != nil {
		panic(err)
	}
	mux := http.NewServeMux()
	mux.Handle("GET /static/", http.StripPrefix("/static/", http.FileServerFS(static)))
	mux.HandleFunc("GET /{$}", s.index)
	mux.HandleFunc("POST /join", s.join)
	mux.HandleFunc("GET /chat", s.chat)
	mux.HandleFunc("GET /screen", s.screen)
	mux.HandleFunc("GET /qr.png", s.qrCode)
	mux.HandleFunc("POST /messages", s.postMessage)
	mux.HandleFunc("GET /events", s.events)
	return mux
}

func username(r *http.Request) string {
	c, err := r.Cookie(cookieName)
	if err != nil {
		return ""
	}
	return cleanName(c.Value)
}

// cleanName trims the name and returns "" if it is not acceptable.
func cleanName(s string) string {
	s = strings.TrimSpace(s)
	n := utf8.RuneCountInString(s)
	if n == 0 || n > maxUserLen || !utf8.ValidString(s) {
		return ""
	}
	return s
}

func (s *Server) render(w http.ResponseWriter, name string, data any) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := s.tmpl.ExecuteTemplate(w, name, data); err != nil {
		log.Printf("template %s: %v", name, err)
	}
}

func (s *Server) index(w http.ResponseWriter, r *http.Request) {
	s.render(w, "index.html", map[string]any{"User": username(r)})
}

func (s *Server) join(w http.ResponseWriter, r *http.Request) {
	name := cleanName(r.FormValue("user"))
	if name == "" {
		w.WriteHeader(http.StatusBadRequest)
		s.render(w, "index.html", map[string]any{
			"User":  r.FormValue("user"),
			"Error": fmt.Sprintf("Username must have 1 to %d characters.", maxUserLen),
		})
		return
	}
	http.SetCookie(w, &http.Cookie{
		Name:     cookieName,
		Value:    name,
		Path:     "/",
		MaxAge:   7 * 24 * 3600,
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
	})
	http.Redirect(w, r, "/chat", http.StatusSeeOther)
}

func (s *Server) chat(w http.ResponseWriter, r *http.Request) {
	user := username(r)
	if user == "" {
		http.Redirect(w, r, "/", http.StatusSeeOther)
		return
	}
	s.renderMessages(w, "chat.html", map[string]any{"User": user})
}

// screen shows only the live message list (e.g. for a projector), plus a
// QR code with the join URL; no username needed.
func (s *Server) screen(w http.ResponseWriter, r *http.Request) {
	s.renderMessages(w, "screen.html", map[string]any{"JoinURL": joinURL(r)})
}

// renderMessages renders a page that includes the live message list;
// data holds the page's other fields.
func (s *Server) renderMessages(w http.ResponseWriter, page string, data map[string]any) {
	history := s.hub.History()
	var lastID uint64
	if len(history) > 0 {
		lastID = history[len(history)-1].ID
	}
	data["Messages"] = history
	data["LastID"] = lastID
	s.render(w, page, data)
}

// joinURL is the URL other machines should open to join. It uses the host
// the request came in on, but if that is loopback (the screen is open on
// the server machine itself) it substitutes the machine's LAN address.
func joinURL(r *http.Request) string {
	host, port, err := net.SplitHostPort(r.Host)
	if err != nil {
		host, port = r.Host, ""
	}
	ip := net.ParseIP(host)
	if host == "localhost" || (ip != nil && ip.IsLoopback()) {
		if ips := lanIPs(); len(ips) > 0 {
			host = ips[0]
		}
	}
	if port != "" {
		host = net.JoinHostPort(host, port)
	}
	return "http://" + host + "/"
}

func (s *Server) qrCode(w http.ResponseWriter, r *http.Request) {
	code, err := qr.Encode(joinURL(r), qr.M)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "image/png")
	w.Header().Set("Cache-Control", "no-cache")
	w.Write(code.PNG())
}

func (s *Server) postMessage(w http.ResponseWriter, r *http.Request) {
	user := username(r)
	if user == "" {
		http.Error(w, "join first", http.StatusUnauthorized)
		return
	}
	text := strings.TrimSpace(r.FormValue("text"))
	if text == "" || !utf8.ValidString(text) {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	if utf8.RuneCountInString(text) > maxTextLen {
		text = string([]rune(text)[:maxTextLen])
	}
	s.hub.Post(user, text)
	w.WriteHeader(http.StatusNoContent)
}

// events streams new messages as Server-Sent Events. Each event carries
// the message ID, so a reconnecting browser sends Last-Event-ID and gets
// whatever it missed. The first connection uses ?after= from the page.
func (s *Server) events(w http.ResponseWriter, r *http.Request) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "streaming unsupported", http.StatusInternalServerError)
		return
	}
	afterStr := r.Header.Get("Last-Event-ID")
	if afterStr == "" {
		afterStr = r.URL.Query().Get("after")
	}
	after, _ := strconv.ParseUint(afterStr, 10, 64)

	ch, backlog := s.hub.Subscribe(after)
	defer s.hub.Unsubscribe(ch)

	h := w.Header()
	h.Set("Content-Type", "text/event-stream")
	h.Set("Cache-Control", "no-cache")
	h.Set("Connection", "keep-alive")
	w.WriteHeader(http.StatusOK)

	for _, m := range backlog {
		if err := s.writeEvent(w, m); err != nil {
			return
		}
	}
	flusher.Flush()

	tick := time.NewTicker(heartbeat)
	defer tick.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case m := <-ch:
			if err := s.writeEvent(w, m); err != nil {
				return
			}
			flusher.Flush()
		case <-tick.C:
			if _, err := fmt.Fprint(w, ": ping\n\n"); err != nil {
				return
			}
			flusher.Flush()
		}
	}
}

func (s *Server) writeEvent(w http.ResponseWriter, m Message) error {
	var buf bytes.Buffer
	if err := s.tmpl.ExecuteTemplate(&buf, "message.html", m); err != nil {
		return err
	}
	fmt.Fprintf(w, "id: %d\nevent: message\n", m.ID)
	for line := range strings.SplitSeq(strings.TrimRight(buf.String(), "\n"), "\n") {
		fmt.Fprintf(w, "data: %s\n", line)
	}
	_, err := fmt.Fprint(w, "\n")
	return err
}
