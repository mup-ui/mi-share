// mi-share: local network file transfer with active sessions.
package main

import (
	"embed"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

//go:embed web
var webFS embed.FS

const (
	sessionTTL  = 6 * time.Hour
	maxNameLen  = 120
	devicesName = "mi-share"
)

// port is the HTTP and discovery port. Default 8080, changeable with
// the -port flag or the MISHARE_PORT environment variable.
var port = 8080

type FileEntry struct {
	ID       string    `json:"id"`
	Name     string    `json:"name"`
	Size     int64     `json:"size"`
	AddedAt  time.Time `json:"addedAt"`
	Sender   string    `json:"sender"`
	Downloads int      `json:"downloads"`
}

type Session struct {
	ID        string      `json:"id"`
	Title     string      `json:"title"`
	Device    string      `json:"device"`
	CreatedAt time.Time   `json:"createdAt"`
	LastSeen  time.Time   `json:"lastSeen"`
	Files     []*FileEntry `json:"files"`
}

type Hub struct {
	mu       sync.Mutex
	sessions map[string]*Session
	dir      string
	subs     map[chan []byte]struct{}
}

func newHub(dir string) *Hub {
	return &Hub{sessions: map[string]*Session{}, dir: dir, subs: map[chan []byte]struct{}{}}
}

func (h *Hub) snapshot() []byte {
	h.mu.Lock()
	defer h.mu.Unlock()
	list := make([]*Session, 0, len(h.sessions))
	now := time.Now()
	for id, s := range h.sessions {
		if now.Sub(s.LastSeen) > sessionTTL {
			delete(h.sessions, id)
			os.RemoveAll(filepath.Join(h.dir, id))
			continue
		}
		list = append(list, s)
	}
	sort.Slice(list, func(i, j int) bool { return list[i].CreatedAt.After(list[j].CreatedAt) })
	b, _ := json.Marshal(list)
	return b
}

func (h *Hub) broadcast() {
	msg := h.snapshot()
	h.mu.Lock()
	for ch := range h.subs {
		select {
		case ch <- msg:
		default:
		}
	}
	h.mu.Unlock()
}

func (h *Hub) subscribe() chan []byte {
	ch := make(chan []byte, 8)
	h.mu.Lock()
	h.subs[ch] = struct{}{}
	h.mu.Unlock()
	return ch
}

func (h *Hub) unsubscribe(ch chan []byte) {
	h.mu.Lock()
	delete(h.subs, ch)
	h.mu.Unlock()
}

func (h *Hub) createSession(title, device string) *Session {
	id := newID()
	s := &Session{ID: id, Title: title, Device: device, CreatedAt: time.Now(), LastSeen: time.Now()}
	h.mu.Lock()
	h.sessions[id] = s
	h.mu.Unlock()
	os.MkdirAll(filepath.Join(h.dir, id), 0o755)
	h.broadcast()
	return s
}

func (h *Hub) get(id string) *Session {
	h.mu.Lock()
	defer h.mu.Unlock()
	s := h.sessions[id]
	if s != nil {
		s.LastSeen = time.Now()
	}
	return s
}

func (h *Hub) addFile(s *Session, name, sender string, size int64) *FileEntry {
	f := &FileEntry{ID: newID(), Name: sanitize(name), Size: size, AddedAt: time.Now(), Sender: sender}
	h.mu.Lock()
	s.Files = append(s.Files, f)
	h.mu.Unlock()
	h.broadcast()
	return f
}

func (h *Hub) deleteSession(id string) {
	h.mu.Lock()
	delete(h.sessions, id)
	h.mu.Unlock()
	os.RemoveAll(filepath.Join(h.dir, id))
	h.broadcast()
}

func sanitize(name string) string {
	name = filepath.Base(strings.ReplaceAll(name, "\\", "/"))
	if name == "." || name == ".." || name == "" {
		name = "file"
	}
	if len(name) > maxNameLen {
		name = name[len(name)-maxNameLen:]
	}
	return name
}

func newID() string {
	b := make([]byte, 8)
	f, err := os.Open("/dev/urandom")
	if err != nil {
		return fmt.Sprintf("%x", time.Now().UnixNano())
	}
	defer f.Close()
	io.ReadFull(f, b)
	return fmt.Sprintf("%x", b)
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(v)
}

func localIP() string {
	conn, err := net.Dial("udp", "8.8.8.8:80")
	if err != nil {
		return "127.0.0.1"
	}
	defer conn.Close()
	return conn.LocalAddr().(*net.UDPAddr).IP.String()
}

func main() {
	if p := os.Getenv("MISHARE_PORT"); p != "" {
		if n, err := strconv.Atoi(p); err == nil && n > 0 && n < 65536 {
			port = n
		}
	}
	flag.IntVar(&port, "port", port, "port to listen on (HTTP and discovery)")
	flag.Parse()

	dir := "mi-share-data"
	if p := os.Getenv("MISHARE_DIR"); p != "" {
		dir = p
	}
	os.MkdirAll(dir, 0o755)
	hub := newHub(dir)

	subfs, _ := fs.Sub(webFS, "web")
	mux := http.NewServeMux()

	mux.Handle("/", http.FileServer(http.FS(subfs)))

	mux.HandleFunc("/api/info", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, 200, map[string]any{
			"app": devicesName, "ip": localIP(), "port": port,
			"sessions": len(hub.sessions), "time": time.Now(),
		})
	})

	mux.HandleFunc("/api/sessions", func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet:
			w.Header().Set("Content-Type", "application/json")
			w.Write(hub.snapshot())
		case http.MethodPost:
			var in struct{ Title, Device string }
			json.NewDecoder(io.LimitReader(r.Body, 4096)).Decode(&in)
			if in.Title == "" {
				in.Title = "Transfer"
			}
			if in.Device == "" {
				in.Device = "Unknown device"
			}
			writeJSON(w, 200, hub.createSession(in.Title, in.Device))
		default:
			w.WriteHeader(http.StatusMethodNotAllowed)
		}
	})

	mux.HandleFunc("/api/events", func(w http.ResponseWriter, r *http.Request) {
		fl, ok := w.(http.Flusher)
		if !ok {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		w.Header().Set("Cache-Control", "no-cache")
		ch := hub.subscribe()
		defer hub.unsubscribe(ch)
		w.Write([]byte("data: " + string(hub.snapshot()) + "\n\n"))
		fl.Flush()
		tick := time.NewTicker(25 * time.Second)
		defer tick.Stop()
		for {
			select {
			case <-r.Context().Done():
				return
			case msg := <-ch:
				w.Write([]byte("data: " + string(msg) + "\n\n"))
				fl.Flush()
			case <-tick.C:
				w.Write([]byte(": ping\n\n"))
				fl.Flush()
			}
		}
	})

	mux.HandleFunc("/api/sessions/", func(w http.ResponseWriter, r *http.Request) {
		parts := strings.Split(strings.Trim(r.URL.Path, "/"), "/")
		// /api/sessions/{id}[/files[/fid]]
		if len(parts) < 3 {
			writeJSON(w, 404, map[string]string{"error": "not found"})
			return
		}
		s := hub.get(parts[2])
		if s == nil {
			writeJSON(w, 404, map[string]string{"error": "session not found"})
			return
		}
		if len(parts) == 3 {
			if r.Method == http.MethodDelete {
				hub.deleteSession(parts[2])
				w.WriteHeader(204)
				return
			}
			writeJSON(w, 200, s)
			return
		}
		if parts[3] != "files" {
			writeJSON(w, 404, map[string]string{"error": "not found"})
			return
		}
		switch r.Method {
		case http.MethodPost:
			name := r.Header.Get("X-File-Name")
			sender := r.Header.Get("X-Sender")
			if name == "" {
				name = "file"
			}
			tmp, err := os.CreateTemp(filepath.Join(hub.dir, s.ID), "upload-*")
			if err != nil {
				writeJSON(w, 500, map[string]string{"error": err.Error()})
				return
			}
			size, err := io.Copy(tmp, r.Body)
			closeErr := tmp.Close()
			if err != nil || closeErr != nil {
				os.Remove(tmp.Name())
				writeJSON(w, 500, map[string]string{"error": "transfer failed"})
				return
			}
			f := hub.addFile(s, name, sender, size)
			dst := filepath.Join(hub.dir, s.ID, f.ID)
			if err := os.Rename(tmp.Name(), dst); err != nil {
				os.Remove(tmp.Name())
				writeJSON(w, 500, map[string]string{"error": err.Error()})
				return
			}
			writeJSON(w, 200, f)
		case http.MethodGet:
			var fid string
			if len(parts) >= 5 {
				fid = parts[4]
			}
			hub.mu.Lock()
			var found *FileEntry
			for _, f := range s.Files {
				if f.ID == fid {
					found = f
				}
			}
			hub.mu.Unlock()
			if found == nil {
				writeJSON(w, 404, map[string]string{"error": "file not found"})
				return
			}
			if r.URL.Query().Get("meta") == "1" {
				writeJSON(w, 200, found)
				return
			}
			hub.mu.Lock()
			found.Downloads++
			hub.mu.Unlock()
			w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename*=UTF-8''%s", urlEscape(found.Name)))
			http.ServeFile(w, r, filepath.Join(hub.dir, s.ID, found.ID))
		default:
			w.WriteHeader(http.StatusMethodNotAllowed)
		}
	})

	// UDP discovery responder
	go func() {
		addr := &net.UDPAddr{IP: net.IPv4zero, Port: port}
		conn, err := net.ListenUDP("udp4", addr)
		if err != nil {
			log.Println("discovery disabled:", err)
			return
		}
		defer conn.Close()
		buf := make([]byte, 64)
		for {
			n, ra, err := conn.ReadFromUDP(buf)
			if err != nil {
				return
			}
			if string(buf[:n]) == "MI-SHARE-DISCOVER" {
				reply := fmt.Sprintf("MI-SHARE:%s:%d", localIP(), port)
				conn.WriteToUDP([]byte(reply), ra)
			}
		}
	}()

	ip := localIP()
	log.Printf("mi-share running:  http://%s:%d  (localhost: http://localhost:%d)", ip, port, port)
	log.Printf("Files are saved in: %s", dir)
	if err := http.ListenAndServe(fmt.Sprintf(":%d", port), mux); err != nil {
		log.Fatal(err)
	}
}

func urlEscape(s string) string {
	var b strings.Builder
	for _, r := range s {
		if r < 0x21 || r > 0x7e || strings.ContainsRune(`%"#<>?[\]^`+"`{}", r) {
			fmt.Fprintf(&b, "%%%02X", r)
		} else {
			b.WriteRune(r)
		}
	}
	return b.String()
}
