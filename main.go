package main

import (
	"bytes"
	"crypto/rand"
	"embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

//go:embed ui
var uiFiles embed.FS

// version is set when a release is built. See .github/workflows/build.yml.
var version = "development build"

const gameFolder = "Trails in the Sky 1st Chapter"

type config struct {
	GamePath string                     `json:"gamePath,omitempty"`
	Applied  map[string]edit            `json:"applied,omitempty"`
	Presets  map[string]map[string]edit `json:"presets,omitempty"`
}

type app struct {
	mu      sync.Mutex
	dir     string
	cfg     config
	tables  []*tableFile
	token   string
	host    string
	windows atomic.Int32
	seen    atomic.Bool
}

func (a *app) save() error {
	b, err := json.MarshalIndent(a.cfg, "", "  ")
	if err != nil {
		return err
	}
	p := filepath.Join(a.dir, "settings.json")
	if err := os.WriteFile(p+".tmp", b, 0o644); err != nil {
		return err
	}
	return os.Rename(p+".tmp", p)
}

func pacDirOf(p string) string {
	p = strings.Trim(strings.TrimSpace(p), `"`)
	if p == "" {
		return ""
	}
	for _, d := range []string{filepath.Join(p, "pac", "steam"), filepath.Join(p, "steam"), p} {
		if _, err := os.Stat(filepath.Join(d, "table_en.pac")); err == nil {
			return d
		}
	}
	return ""
}

var libPath = regexp.MustCompile(`"path"\s+"([^"]+)"`)

func (a *app) findGame() string {
	if d := pacDirOf(os.Getenv("SKYEDIT_GAME")); d != "" {
		return d
	}
	if d := pacDirOf(a.cfg.GamePath); d != "" {
		return d
	}
	roots := steamRoots()
	for _, r := range append([]string(nil), roots...) {
		b, err := os.ReadFile(filepath.Join(r, "steamapps", "libraryfolders.vdf"))
		if err != nil {
			continue
		}
		for _, m := range libPath.FindAllStringSubmatch(string(b), -1) {
			roots = append(roots, strings.ReplaceAll(m[1], `\\`, `\`))
		}
	}
	for _, r := range roots {
		if d := pacDirOf(filepath.Join(r, "steamapps", "common", gameFolder)); d != "" {
			return d
		}
	}
	return ""
}

func friendly(err error) string {
	switch {
	case isLocked(err):
		return "The game is using its files. Close the game, then try again."
	case errors.Is(err, fs.ErrPermission):
		return "Windows blocked access to the game files. Close the game and try again. If that doesn't help, right-click this app and choose Run as administrator."
	}
	s := err.Error()
	return strings.ToUpper(s[:1]) + s[1:] + "."
}

func (a *app) state() map[string]any {
	out := map[string]any{"found": false, "presets": a.cfg.Presets, "appVersion": version,
		"backups": filepath.Join(a.dir, "backups"), "customPath": a.cfg.GamePath != ""}
	d := a.findGame()
	if d == "" {
		return out
	}
	out["path"] = strings.TrimSuffix(d, filepath.Join(string(filepath.Separator), "pac", "steam"))
	ts, err := openAll(d, filepath.Join(a.dir, "backups"))
	if err != nil {
		out["error"] = friendly(err)
		return out
	}
	sk, gr, err := listSkills(ts[0])
	if err != nil {
		out["error"] = friendly(err)
		return out
	}
	a.tables = ts
	clean := true
	for _, t := range ts {
		clean = clean && bytes.Equal(t.cur, t.orig)
	}
	out["found"], out["gameVersion"], out["skills"], out["grades"] = true, ts[0].version, sk, gr
	out["quartz"] = listQuartz(ts[0])
	out["quartzChoices"] = quartzChoices(ts[0])
	out["staleRanks"] = staleRanks(ts[0])
	if clean && len(a.cfg.Applied) > 0 {
		out["lost"] = a.cfg.Applied
	}
	return out
}

func (a *app) write(edits map[string]edit) error {
	if len(a.tables) == 0 {
		return errors.New("the game files are not open")
	}
	next := make([][]byte, len(a.tables))
	for i, t := range a.tables {
		n, err := t.build(edits)
		if err != nil {
			return err
		}
		next[i] = n
	}
	if err := writeAll(a.tables, next); err != nil {
		return err
	}
	a.cfg.Applied = edits
	if err := a.save(); err != nil {
		return fmt.Errorf("the game was changed, but the app could not save its settings: %w", err)
	}
	return nil
}

func (a *app) api(fn func(r *http.Request) error) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Host != a.host || r.Header.Get("X-Token") != a.token {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, 4<<20)
		a.mu.Lock()
		defer a.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		if fn != nil {
			if err := fn(r); err != nil {
				w.WriteHeader(http.StatusBadRequest)
				json.NewEncoder(w).Encode(map[string]string{"error": friendly(err)})
				return
			}
		}
		json.NewEncoder(w).Encode(a.state())
	}
}

func (a *app) routes() http.Handler {
	m := http.NewServeMux()
	sub, _ := fs.Sub(uiFiles, "ui")
	files := http.FileServer(http.FS(sub))
	m.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.Host != a.host {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		files.ServeHTTP(w, r)
	})
	m.HandleFunc("GET /api/state", a.api(nil))
	m.HandleFunc("POST /api/apply", a.api(func(r *http.Request) error {
		var e map[string]edit
		if err := json.NewDecoder(r.Body).Decode(&e); err != nil {
			return errors.New("the changes could not be read")
		}
		return a.write(e)
	}))
	m.HandleFunc("POST /api/restore", a.api(func(r *http.Request) error { return a.write(map[string]edit{}) }))
	m.HandleFunc("POST /api/forget", a.api(func(r *http.Request) error { a.cfg.Applied = nil; return a.save() }))
	m.HandleFunc("POST /api/path", a.api(func(r *http.Request) error {
		var b struct{ Path string }
		json.NewDecoder(r.Body).Decode(&b)
		old := a.findGame()
		b.Path = strings.Trim(strings.TrimSpace(b.Path), `"`)
		// An empty path goes back to finding the game through Steam.
		if b.Path != "" && pacDirOf(b.Path) == "" {
			return errors.New("no game files in that folder. Choose the one that contains sora_1st.exe")
		}
		a.cfg.GamePath = b.Path
		if old != "" && a.findGame() != old {
			a.cfg.Applied = nil // those edits belong to the other copy of the game
		}
		return a.save()
	}))
	m.HandleFunc("POST /api/open-backups", a.api(func(r *http.Request) error {
		d := filepath.Join(a.dir, "backups")
		if err := os.MkdirAll(d, 0o755); err != nil {
			return err
		}
		return openFolder(d)
	}))
	m.HandleFunc("POST /api/preset", a.api(func(r *http.Request) error {
		var b struct {
			Name   string
			Edits  map[string]edit
			Delete bool
		}
		if err := json.NewDecoder(r.Body).Decode(&b); err != nil {
			return errors.New("the preset could not be read")
		}
		b.Name = strings.TrimSpace(b.Name)
		if b.Name == "" || len(b.Name) > 200 {
			return errors.New("give the preset a name")
		}
		if b.Delete {
			delete(a.cfg.Presets, b.Name)
		} else {
			if a.cfg.Presets == nil {
				a.cfg.Presets = map[string]map[string]edit{}
			}
			a.cfg.Presets[b.Name] = b.Edits
		}
		return a.save()
	}))
	// Held open by the window, so the app knows when to quit.
	m.HandleFunc("GET /alive", func(w http.ResponseWriter, r *http.Request) {
		if r.Host != a.host || r.URL.Query().Get("t") != a.token {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprint(w, ": ok\n\n")
		w.(http.Flusher).Flush()
		a.windows.Add(1)
		a.seen.Store(true)
		<-r.Context().Done()
		a.windows.Add(-1)
	})
	return m
}

func openWindow(url, dir string) {
	for _, root := range []string{os.Getenv("ProgramFiles(x86)"), os.Getenv("ProgramFiles"), os.Getenv("LocalAppData")} {
		for _, exe := range []string{`Microsoft\Edge\Application\msedge.exe`, `Google\Chrome\Application\chrome.exe`} {
			p := filepath.Join(root, exe)
			if _, err := os.Stat(p); root == "" || err != nil {
				continue
			}
			// A guest window never signs in, so Edge doesn't offer to sync a new profile.
			c := exec.Command(p, "--app="+url, "--guest", "--user-data-dir="+filepath.Join(dir, "browser"),
				"--disable-sync", "--no-first-run", "--no-default-browser-check", "--window-size=1320,860")
			if c.Start() == nil {
				go c.Wait()
				return
			}
		}
	}
	if err := exec.Command("rundll32", "url.dll,FileProtocolHandler", url).Start(); err != nil {
		alert("Could not open a browser window. Open this address yourself:\n\n" + url)
	}
}

func main() {
	base, err := os.UserConfigDir()
	if err != nil {
		alert("Could not find a place to keep backups: " + err.Error())
		return
	}
	a := &app{dir: filepath.Join(base, "SkySkillEditor")}
	if err := os.MkdirAll(a.dir, 0o755); err != nil {
		alert("Could not create the backup folder: " + err.Error())
		return
	}
	if b, err := os.ReadFile(filepath.Join(a.dir, "settings.json")); err == nil {
		if json.Unmarshal(b, &a.cfg) != nil {
			os.Rename(filepath.Join(a.dir, "settings.json"), filepath.Join(a.dir, "settings-unreadable.json"))
			a.cfg = config{}
		}
	}
	migrate(a.cfg.Applied)
	for _, p := range a.cfg.Presets {
		migrate(p)
	}
	k := make([]byte, 16)
	rand.Read(k)
	a.token = hex.EncodeToString(k)
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		alert("Could not start: " + err.Error())
		return
	}
	a.host = l.Addr().String()
	url := "http://" + a.host + "/#" + a.token
	if os.Getenv("SKYEDIT_NOOPEN") != "" {
		fmt.Println(url)
	} else {
		// Versions up to 1.0.1 kept a normal browser profile here, which Edge could sign in to.
		go os.RemoveAll(filepath.Join(a.dir, "window"))
		cache, err := os.UserCacheDir()
		if err != nil {
			cache = base
		}
		openWindow(url, filepath.Join(cache, "SkySkillEditor"))
	}
	go func() {
		idle := 0
		for range time.Tick(time.Second) {
			if a.windows.Load() > 0 {
				idle = 0
			} else if idle++; (a.seen.Load() && idle > 6) || idle > 180 {
				a.mu.Lock() // let a save in progress finish
				os.Exit(0)
			}
		}
	}()
	http.Serve(l, a.routes())
}
