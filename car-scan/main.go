// car-scan checks a car through an ELM327 adapter and writes an Arabic report.
// It opens one page in the browser with one button. It only reads.
package main

import (
	"embed"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/alibh9/my-project/car-scan/link"
	"github.com/alibh9/my-project/car-scan/obd"
)

//go:embed web/index.html
var web embed.FS

type state struct {
	Running bool               `json:"running"`
	Step    string             `json:"step"`
	Percent int                `json:"percent"`
	Live    map[string]float64 `json:"live,omitempty"`
	Error   string             `json:"error,omitempty"`
	Report  *obd.Report        `json:"report,omitempty"`
	Saved   string             `json:"saved,omitempty"`
}

type app struct {
	mu       sync.Mutex
	st       state
	lastSeen time.Time
	port     string
	dir      string
	opts     obd.Options
}

func (a *app) set(f func(*state)) {
	a.mu.Lock()
	defer a.mu.Unlock()
	f(&a.st)
}

func main() {
	port := flag.String("port", "", "serial port of the adapter (default: search)")
	litres := flag.Float64("engine", 3.5, "engine size in litres")
	idle := flag.Duration("idle", 30*time.Second, "how long to read at idle")
	rev := flag.Duration("rev", 20*time.Second, "how long to read at 2500 rpm (0 to skip)")
	revWait := flag.Duration("rev-wait", 60*time.Second, "how long to wait for 2500 rpm")
	once := flag.Bool("once", false, "scan once without the page and print the report as JSON")
	list := flag.Bool("list", false, "list the places where an adapter might be, then stop")
	out := flag.String("out", "", "folder for reports (default: reports next to the program)")
	noOpen := flag.Bool("no-open", false, "print the page address instead of opening the browser")
	flag.Parse()

	if *list {
		for _, c := range link.Find(func(s string) { fmt.Println(s) }) {
			fmt.Println("candidate:", c.Name)
		}
		return
	}
	dir := *out
	if dir == "" {
		exe, err := os.Executable()
		if err != nil {
			exe = "."
		}
		dir = filepath.Join(filepath.Dir(exe), "reports")
	}
	a := &app{port: *port, dir: dir, lastSeen: time.Now(),
		opts: obd.Options{Idle: *idle, Rev: *rev, RevWait: *revWait, Litres: *litres}}
	if *once {
		a.st.Running = true
		a.scan()
		json.NewEncoder(os.Stdout).Encode(a.st)
		if a.st.Error != "" {
			os.Exit(1)
		}
		return
	}
	if err := a.serve(*noOpen); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func (a *app) serve(noOpen bool) error {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return err
	}
	host := l.Addr().String()
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		b, _ := web.ReadFile("web/index.html")
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Write(b)
	})
	mux.HandleFunc("GET /state", func(w http.ResponseWriter, r *http.Request) {
		a.mu.Lock()
		defer a.mu.Unlock()
		a.lastSeen = time.Now()
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(a.st)
	})
	mux.HandleFunc("POST /scan", func(w http.ResponseWriter, r *http.Request) {
		a.mu.Lock()
		defer a.mu.Unlock()
		if !a.st.Running {
			a.st = state{Running: true, Step: "أدوّر القطعة"}
			go a.scan()
		}
		w.WriteHeader(http.StatusNoContent)
	})
	guard := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Only our own page may talk to us, not another site open in the browser.
		if o := r.Header.Get("Origin"); r.Host != host || o != "" && o != "http://"+host {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		mux.ServeHTTP(w, r)
	})
	go func() { // stop by ourselves some time after the page is closed
		for range time.Tick(30 * time.Second) {
			a.mu.Lock()
			idle := !a.st.Running && time.Since(a.lastSeen) > 10*time.Minute
			a.mu.Unlock()
			if idle {
				os.Exit(0)
			}
		}
	}()
	if noOpen {
		fmt.Println("http://" + host + "/")
	} else {
		openBrowser("http://" + host + "/")
	}
	return http.Serve(l, guard)
}

func openBrowser(url string) {
	if runtime.GOOS == "windows" {
		exec.Command("rundll32", "url.dll,FileProtocolHandler", url).Start()
		return
	}
	exec.Command("xdg-open", url).Start()
}

func (a *app) scan() {
	var log strings.Builder
	var logMu sync.Mutex
	note := func(s string) {
		logMu.Lock()
		defer logMu.Unlock()
		fmt.Fprintf(&log, "%s %s\n", time.Now().Format("15:04:05.000"), s)
	}
	name := "car-" + time.Now().Format("2006-01-02_15-04-05")
	r, err := a.run(note)
	msg := ""
	if err != nil {
		note("stopped: " + err.Error())
		msg = explain(err)
	}
	saved, saveErr := a.save(name, r, func() string { logMu.Lock(); defer logMu.Unlock(); return log.String() }())
	if saveErr != nil && msg == "" {
		msg = "الفحص خلص بس ما قدرت أحفظ التقرير: " + saveErr.Error()
	}
	a.set(func(s *state) { *s = state{Percent: 100, Report: r, Error: msg, Saved: saved} })
}

var errNoAdapter = errors.New("no adapter found")

func (a *app) run(note func(string)) (*obd.Report, error) {
	step := func(p obd.Progress) {
		a.set(func(s *state) { s.Step, s.Percent, s.Live = p.Step, p.Percent, p.Live })
	}
	step(obd.Progress{Step: "أدوّر القطعة", Percent: 2})
	cands := link.Serial(a.port)
	if a.port == "" {
		cands = link.Find(note)
	}
	for _, c := range cands {
		note("trying " + c.Name)
		rw, err := c.Open()
		if err != nil {
			note(err.Error())
			continue
		}
		e := obd.NewElm(rw, note)
		if err := e.Identify(5 * time.Second); err != nil {
			note(err.Error())
			e.Close()
			continue
		}
		defer e.Close()
		step(obd.Progress{Step: "لقيت القطعة، أكلّم السيارة (ممكن ياخذ دقيقة)", Percent: 6})
		if err := e.ConnectCar(); err != nil {
			return nil, err
		}
		o := a.opts
		o.OnStep = step
		return obd.Scan(e, c.Name, o)
	}
	return nil, errNoAdapter
}

func explain(err error) string {
	switch {
	case errors.Is(err, errNoAdapter):
		return "ما لقيت القطعة. تأكد إنها مشبوكة في السيارة ولمبتها شغالة، ومربوطة ببلوتوث اللابتوب، وما في برنامج ثاني يستخدمها."
	case errors.Is(err, obd.ErrNoCar):
		return "القطعة شغالة بس السيارة ما جاوبت. شغّل المكينة وعيد الفحص. إذا تكرر، ممكن السيارة ما تدعم OBD2 القياسي."
	default:
		return "انقطع الاتصال بالقطعة وسط الفحص. قرّب اللابتوب من السيارة وعيد الفحص."
	}
}

func (a *app) save(name string, r *obd.Report, log string) (string, error) {
	if err := os.MkdirAll(a.dir, 0o755); err != nil {
		return "", err
	}
	if err := os.WriteFile(filepath.Join(a.dir, name+".log"), []byte(log), 0o644); err != nil {
		return "", err
	}
	if r == nil {
		return "", nil
	}
	b, err := json.MarshalIndent(r, "", "  ")
	if err != nil {
		return "", err
	}
	path := filepath.Join(a.dir, name+".json")
	return path, os.WriteFile(path, b, 0o644)
}
