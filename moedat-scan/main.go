// Moedat Scan reads fault codes and live data from heavy equipment through
// an RP1210 adapter, with an Arabic interface in the browser.
package main

import (
	"crypto/rand"
	"embed"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/alibh9/my-project/moedat-scan/adapter"
	"github.com/alibh9/my-project/moedat-scan/proto"
)

//go:embed web/index.html
var web embed.FS

const version = "0.3"

type server struct {
	token string
	host  string
	mu    sync.Mutex // guards sess, and serialises connect and disconnect
	sess  *Session
}

func main() {
	addr := flag.String("addr", "127.0.0.1:0", "listen address")
	noOpen := flag.Bool("no-browser", false, "do not open the browser")
	flag.Parse()

	l, err := net.Listen("tcp", *addr)
	if err != nil {
		log.Fatal(err)
	}
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		log.Fatal(err)
	}
	s := &server{token: hex.EncodeToString(b), host: l.Addr().String()}
	url := "http://" + s.host + "/"
	fmt.Println("Moedat Scan " + version)
	fmt.Println(url)
	fmt.Println("Keep this window open while you use the program. Close it to exit.")
	if !*noOpen {
		if err := openBrowser(url); err != nil {
			fmt.Println("Open the address above in your browser.")
		}
	}
	log.Fatal(http.Serve(l, s.routes()))
}

func (s *server) routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", s.page)
	mux.HandleFunc("GET /api/adapters", s.adapters)
	mux.HandleFunc("GET /api/state", s.state)
	mux.HandleFunc("GET /api/lookup", s.lookup)
	mux.HandleFunc("POST /api/connect", s.connect)
	mux.HandleFunc("POST /api/disconnect", s.disconnect)
	mux.HandleFunc("POST /api/allow-clear", s.allowClear)
	mux.HandleFunc("POST /api/clear", s.clear)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Only this program's own page may use the API: the Host check stops
		// DNS rebinding, the token stops other websites.
		if r.Host != s.host {
			http.Error(w, "wrong host", http.StatusForbidden)
			return
		}
		if strings.HasPrefix(r.URL.Path, "/api/") && r.Header.Get("X-Token") != s.token {
			http.Error(w, "wrong token", http.StatusForbidden)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Frame-Options", "DENY")
		mux.ServeHTTP(w, r)
	})
}

func (s *server) page(w http.ResponseWriter, _ *http.Request) {
	b, err := web.ReadFile("web/index.html")
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	page := strings.NewReplacer("{{TOKEN}}", s.token, "{{VERSION}}", version).Replace(string(b))
	_, _ = w.Write([]byte(page))
}

func reply(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_ = json.NewEncoder(w).Encode(v)
}

func fail(w http.ResponseWriter, code int, err error) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
}

func (s *server) adapters(w http.ResponseWriter, _ *http.Request) { reply(w, adapter.List()) }

// lookup explains a code typed by the user, in either numbering system.
func (s *server) lookup(w http.ResponseWriter, r *http.Request) {
	id, fmi, err := proto.ParseCode(r.URL.Query().Get("code"))
	if err != nil {
		fail(w, http.StatusBadRequest, err)
		return
	}
	v := faultView{Fault: proto.Fault{SPN: id, FMI: fmi, Count: -1, Kind: "spn"}, Code: fmt.Sprintf("%d-%d", id, fmi), Reason: proto.DescribeFMI(fmi), CatSure: true}
	if r.URL.Query().Get("system") == "cat" {
		v.Kind = "cid"
		v.Part, v.CatSure, v.Known = proto.CatPart(id)
	} else {
		v.Part, v.Known = proto.FaultName(v.Fault, 0)
		if c, ok := proto.CatFor(id); ok {
			v.Cat, v.CatSure = fmt.Sprintf("%d-%d", c.CID, fmi), c.Sure
		}
	}
	reply(w, v)
}

func (s *server) current() *Session {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.sess
}

func (s *server) state(w http.ResponseWriter, _ *http.Request) {
	if c := s.current(); c != nil {
		reply(w, c.view(time.Now()))
		return
	}
	reply(w, stateView{Nodes: []nodeView{}})
}

func (s *server) connect(w http.ResponseWriter, r *http.Request) {
	var q struct {
		Driver  string `json:"driver"`
		ID      int    `json:"id"`
		Sim     bool   `json:"sim"`
		Running bool   `json:"running"`
	}
	if err := json.NewDecoder(r.Body).Decode(&q); err != nil {
		fail(w, http.StatusBadRequest, err)
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.sess != nil {
		s.sess.close()
		s.sess = nil
	}
	if q.Sim {
		s.sess = newSession(adapter.OpenSim(q.Running), "معدة وهمية للتجربة", true)
		reply(w, map[string]bool{"ok": true})
		return
	}
	for _, d := range adapter.List() { // only installed drivers can be loaded
		if d.Driver == q.Driver && d.ID == q.ID {
			c, err := adapter.Open(d)
			if err != nil {
				fail(w, http.StatusBadGateway, err)
				return
			}
			s.sess = newSession(c, d.Name, false)
			reply(w, map[string]bool{"ok": true})
			return
		}
	}
	fail(w, http.StatusNotFound, fmt.Errorf("الوصلة مو موجودة"))
}

func (s *server) disconnect(w http.ResponseWriter, _ *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.sess != nil {
		s.sess.close()
		s.sess = nil
	}
	reply(w, map[string]bool{"ok": true})
}

func (s *server) allowClear(w http.ResponseWriter, r *http.Request) {
	var q struct {
		On bool `json:"on"`
	}
	if err := json.NewDecoder(r.Body).Decode(&q); err != nil {
		fail(w, http.StatusBadRequest, err)
		return
	}
	c := s.current()
	if c == nil {
		fail(w, http.StatusConflict, fmt.Errorf("ما في اتصال"))
		return
	}
	c.allowClear(q.On)
	reply(w, map[string]bool{"ok": true})
}

func (s *server) clear(w http.ResponseWriter, r *http.Request) {
	var q struct {
		Addr byte `json:"addr"`
	}
	if err := json.NewDecoder(r.Body).Decode(&q); err != nil {
		fail(w, http.StatusBadRequest, err)
		return
	}
	c := s.current()
	if c == nil {
		fail(w, http.StatusConflict, fmt.Errorf("ما في اتصال"))
		return
	}
	if err := c.clear(q.Addr); err != nil {
		fail(w, http.StatusConflict, err)
		return
	}
	reply(w, map[string]bool{"ok": true})
}
