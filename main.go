// F108 Studio, by czy. Vibe coded with Claude (AI).

// F108 Studio: a small Windows app for the Aula F108 Pro keyboard.
//
// The app talks to the keyboard over USB HID (package aula, from the
// open-source f108-pro project) and shows its interface in a chromeless
// Microsoft Edge app window, served only to 127.0.0.1 with a per-run token.
//
// Safety: every command is validated against known-good values before it
// reaches the keyboard; firmware is never touched; LCD uploads are capped at
// the 141 frames the screen's flash slot can hold.
//
// Security: loopback only, random per-run token compared in constant time,
// Host and Origin checks (DNS rebinding / cross-site requests), strict JSON
// with size limits, CSP pinned to the embedded script's hash, server timeouts.
package main

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	_ "embed"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"f108studio/aula"
	"f108studio/winutil"
)

//go:embed ui.html
var ui []byte

const (
	preferredPort = 51080
	maxFrames     = 141
	frameBytes    = 240 * 135 * 2
	pageBytes     = 4096
	headerBytes   = 256
	maxJSON       = 64 << 10
	minGap        = 100 * time.Millisecond // breathing room between keyboard transactions
	appID         = "F108 Studio"
	version       = "1.1.0"
	runKey        = `Software\Microsoft\Windows\CurrentVersion\Run`
	maxWaiting    = 4  // writes that may queue at once; more get "busy"
	burst         = 20 // writes allowed back to back...
	refillPerSec  = 3  // ...then this many per second, to spare the keyboard's memory
	repoURL       = "https://github.com/utotoy/F108-pro-software"
)

// openTargets are the only web pages the app will open, in the default browser.
var openTargets = map[string]string{
	"via":    "https://usevia.app/",
	"issues": repoURL + "/issues/new",
	"repo":   repoURL,
}

type app struct {
	mu       sync.Mutex
	dev      *aula.Device
	lastOp   time.Time
	tokens   float64
	waiting  atomic.Int32
	verified bool
	token    string
	origin   string
	host     string
	csp      string
	sent     atomic.Int64
	total    atomic.Int64
	lastPing atomic.Int64
	bye      atomic.Int64
}

// with runs fn against an open keyboard, opening it if needed.
// Any device error closes the handle so the next call reopens cleanly.
// errBusy caps how many writes may wait at once, so a flood of requests
// can't pile up in memory. The app window sends one at a time.
var errBusy = errors.New("busy: the keyboard is still working on earlier changes")

func (a *app) enter() bool {
	if a.waiting.Add(1) > maxWaiting {
		a.waiting.Add(-1)
		return false
	}
	return true
}

func (a *app) with(fn func(d *aula.Device) error) error {
	if !a.enter() {
		return errBusy
	}
	defer a.waiting.Add(-1)
	a.mu.Lock()
	defer a.mu.Unlock()
	a.pace()
	defer func() { a.lastOp = time.Now() }()
	if a.dev == nil {
		if err := identify(); err != nil {
			return err
		}
		d, err := aula.Open()
		if err != nil {
			return errors.New("the keyboard wasn't found. Check the USB cable")
		}
		a.dev = d
	}
	if err := fn(a.dev); err != nil {
		a.dev.Close()
		a.dev = nil
		return err
	}
	return nil
}

// withWireless runs one experimental wireless write, under the same lock and
// write budget as wired writes.
func (a *app) withWireless(fn func() error) error {
	if !a.enter() {
		return errBusy
	}
	defer a.waiting.Add(-1)
	a.mu.Lock()
	defer a.mu.Unlock()
	a.pace()
	defer func() { a.lastOp = time.Now() }()
	return fn()
}

// pace is the write budget: short bursts are fine, endless rapid writes are
// slowed down to spare the keyboard's memory. Call with a.mu held.
func (a *app) pace() {
	a.tokens = min(burst, a.tokens+time.Since(a.lastOp).Seconds()*refillPerSec)
	if a.tokens < 1 {
		time.Sleep(time.Duration((1 - a.tokens) / refillPerSec * float64(time.Second)))
		a.tokens = 1
	}
	if wait := minGap - time.Since(a.lastOp); wait > 0 {
		time.Sleep(wait)
	}
	a.tokens--
}

// identify refuses to talk to anything that doesn't look exactly like the
// F108 Pro firmware this app was built for: right IDs, right interfaces,
// right report sizes. A different board or firmware gets nothing.
func identify() error {
	var cfg, lcd bool
	for _, f := range aula.Scan() {
		if f.VID != 0x0C45 || f.PID != 0x800A {
			continue
		}
		if f.UsagePage == 0xFF13 {
			if f.FeatLen != 0 && f.FeatLen != 65 {
				return errors.New("refused: this keyboard's firmware doesn't match the F108 Pro this app knows")
			}
			cfg = true
		}
		if f.UsagePage == 0xFF68 && f.OutLen != 0 && f.OutLen != 4097 {
			return errors.New("refused: this keyboard's screen interface doesn't match the F108 Pro this app knows")
		}
		lcd = lcd || f.UsagePage == 0xFF68
	}
	_ = lcd
	if !cfg {
		return errors.New("the keyboard wasn't found. Check the USB cable")
	}
	return nil
}

func (a *app) tokenOK(r *http.Request, allowQuery bool) bool {
	t := r.Header.Get("X-Token")
	if t == "" && allowQuery {
		t = r.URL.Query().Get("t")
	}
	return subtle.ConstantTimeCompare([]byte(t), []byte(a.token)) == 1
}

func (a *app) sameOrigin(r *http.Request) bool {
	if r.Host != a.host {
		return false // DNS rebinding or a foreign host name
	}
	if o := r.Header.Get("Origin"); o != "" && o != a.origin {
		return false // another website trying to reach the app
	}
	if s := r.Header.Get("Sec-Fetch-Site"); s != "" && s != "same-origin" && s != "none" {
		return false
	}
	return true
}

func secure(w http.ResponseWriter) {
	h := w.Header()
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("X-Frame-Options", "DENY")
	h.Set("Referrer-Policy", "no-referrer")
	h.Set("Cross-Origin-Opener-Policy", "same-origin")
	h.Set("Cross-Origin-Resource-Policy", "same-origin")
	h.Set("Cache-Control", "no-store")
}

func reply(w http.ResponseWriter, v any, err error) {
	w.Header().Set("Content-Type", "application/json")
	if err != nil {
		w.WriteHeader(http.StatusUnprocessableEntity)
		json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
		return
	}
	if v == nil {
		v = map[string]bool{"ok": true}
	}
	json.NewEncoder(w).Encode(v)
}

// decode reads strict JSON: size-limited, no unknown fields, one value only.
func decode(w http.ResponseWriter, r *http.Request, v any) error {
	if !strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") {
		return errors.New("that request wasn't understood")
	}
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxJSON))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		return errors.New("that request wasn't understood")
	}
	if dec.More() {
		return errors.New("that request wasn't understood")
	}
	return nil
}

func in(v, lo, hi int) bool { return v >= lo && v <= hi }

var errRefused = errors.New("refused: that value isn't one the keyboard is known to accept")

type lightingIn struct {
	Mode, R, G, B, Br, Sp, Dir int
	Colorful                   bool
}

func (l lightingIn) config() (aula.LightingConfig, error) {
	if !in(l.Mode, 0, 19) || !in(l.R, 0, 255) || !in(l.G, 0, 255) || !in(l.B, 0, 255) ||
		!in(l.Br, 0, 5) || !in(l.Sp, 0, 5) || !in(l.Dir, 0, 1) {
		return aula.LightingConfig{}, errRefused
	}
	return aula.LightingConfig{Mode: aula.LightingMode(l.Mode), R: uint8(l.R), G: uint8(l.G), B: uint8(l.B),
		Brightness: uint8(l.Br), Speed: uint8(l.Sp), Direction: uint8(l.Dir), Colorful: l.Colorful}, nil
}

func remapSlot(s [5]int) (aula.KeyRemap, error) {
	src, act, p1, p2, p3 := s[0], s[1], s[2], s[3], s[4]
	if !keyIndex[src] || src == fnKey {
		return aula.KeyRemap{}, errRefused // the Fn key always stays Fn
	}
	ok := false
	switch act {
	case 0x02: // key or shortcut: modifier mask + optional key
		ok = in(p1, 0, 255) && (p2 == 0 || keyHID[p2]) && p3 == 0 && (p1 != 0 || p2 != 0)
	case 0x03: // media
		ok = consumerCodes[p1] && p2 == 0 && p3 == 0
	case 0x07: // mouse
		ok = mouseActions[[3]int{p1, p2, p3}]
	}
	if !ok {
		return aula.KeyRemap{}, errRefused
	}
	return aula.KeyRemap{SourceIndex: uint8(src), Action: aula.RemapAction(act), Param1: uint8(p1), Param2: uint8(p2), Param3: uint8(p3)}, nil
}

func checkLCD(buf []byte) error {
	if len(buf) < pageBytes || len(buf)%pageBytes != 0 {
		return errors.New("the picture data was the wrong size")
	}
	n := int(buf[0])
	if n < 1 || n > maxFrames {
		return fmt.Errorf("refused: more than %d frames could damage the keyboard's screen menus", maxFrames)
	}
	want := (headerBytes + n*frameBytes + pageBytes - 1) / pageBytes * pageBytes
	if len(buf) != want {
		return errors.New("refused: the picture data doesn't match its frame count")
	}
	for i := 1; i <= n; i++ {
		if buf[i] == 0 {
			return errors.New("refused: a frame had no display time")
		}
	}
	return nil
}

func (a *app) routes() http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		secure(w)
		if r.Host != a.host || !a.tokenOK(r, true) {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		w.Header().Set("Content-Security-Policy", a.csp)
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Write(ui)
	})

	api := func(pattern string, allowQueryToken bool, h func(w http.ResponseWriter, r *http.Request)) {
		mux.HandleFunc(pattern, func(w http.ResponseWriter, r *http.Request) {
			secure(w)
			if !a.sameOrigin(r) || !a.tokenOK(r, allowQueryToken) {
				http.Error(w, "forbidden", http.StatusForbidden)
				return
			}
			a.lastPing.Store(time.Now().UnixMilli())
			h(w, r)
		})
	}

	api("GET /api/ping", false, func(w http.ResponseWriter, r *http.Request) {
		reply(w, map[string]string{"app": appID}, nil)
	})

	api("GET /api/status", false, func(w http.ResponseWriter, r *http.Request) {
		found, _, present, screen := detect(false)
		if !present && a.mu.TryLock() {
			if a.dev != nil {
				a.dev.Close()
				a.dev = nil
			}
			a.mu.Unlock()
		}
		reply(w, map[string]any{"connected": present, "screen": present && screen, "found": found,
			"wireless": !present && aula.WirelessPresent()}, nil)
	})

	// Every keyboard plugged in, for "Don't see your keyboard?". Read-only.
	api("GET /api/devices", false, func(w http.ResponseWriter, r *http.Request) {
		found, others, _, _ := detect(true)
		reply(w, map[string]any{"aula": found, "others": others}, nil)
	})

	// Opens one of a fixed list of pages in the default browser. Never an arbitrary URL.
	api("POST /api/open", false, func(w http.ResponseWriter, r *http.Request) {
		var body struct{ Target string }
		if err := decode(w, r, &body); err != nil {
			reply(w, nil, err)
			return
		}
		u, ok := openTargets[body.Target]
		if !ok {
			reply(w, nil, errRefused)
			return
		}
		cmd := exec.Command("rundll32", "url.dll,FileProtocolHandler", u)
		err := cmd.Start()
		if err == nil {
			go cmd.Wait() // release the process handle when it exits
		}
		reply(w, nil, err)
	})

	// The page's goodbye beacon cannot send headers, so this one route takes the token in the URL.
	api("POST /api/bye", true, func(w http.ResponseWriter, r *http.Request) {
		a.bye.Store(time.Now().UnixMilli())
		reply(w, nil, nil)
	})

	api("POST /api/lighting", false, func(w http.ResponseWriter, r *http.Request) {
		var in lightingIn
		if err := decode(w, r, &in); err != nil {
			reply(w, nil, err)
			return
		}
		cfg, err := in.config()
		if err != nil {
			reply(w, nil, err)
			return
		}
		reply(w, nil, a.with(func(d *aula.Device) error { return d.SetLighting(cfg) }))
	})

	// Experimental: lighting over the F108 Pro's 2.4 GHz receiver. Same checks as wired.
	api("POST /api/wireless/lighting", false, func(w http.ResponseWriter, r *http.Request) {
		var in lightingIn
		if err := decode(w, r, &in); err != nil {
			reply(w, nil, err)
			return
		}
		cfg, err := in.config()
		if err != nil {
			reply(w, nil, err)
			return
		}
		reply(w, nil, a.withWireless(func() error { return aula.SetLightingWireless(cfg) }))
	})

	api("POST /api/perkey", false, func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Keys [][4]int
			Br   int
		}
		if err := decode(w, r, &body); err != nil {
			reply(w, nil, err)
			return
		}
		if !in(body.Br, 0, 5) || len(body.Keys) > len(keyIndex) {
			reply(w, nil, errRefused)
			return
		}
		seen := map[int]bool{}
		keys := make([]aula.KeyColor, 0, len(body.Keys))
		for _, k := range body.Keys {
			if !keyIndex[k[0]] || seen[k[0]] || !in(k[1], 0, 255) || !in(k[2], 0, 255) || !in(k[3], 0, 255) {
				reply(w, nil, errRefused)
				return
			}
			seen[k[0]] = true
			keys = append(keys, aula.KeyColor{LightIndex: uint8(k[0]), R: uint8(k[1]), G: uint8(k[2]), B: uint8(k[3])})
		}
		reply(w, nil, a.with(func(d *aula.Device) error { return d.SetPerKeyRGB(keys, uint8(body.Br)) }))
	})

	api("POST /api/remap", false, func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Layer string
			Slots [][5]int
		}
		if err := decode(w, r, &body); err != nil {
			reply(w, nil, err)
			return
		}
		if (body.Layer != "normal" && body.Layer != "fn") || len(body.Slots) > len(keyIndex) {
			reply(w, nil, errRefused)
			return
		}
		seen := map[int]bool{}
		maps := make([]aula.KeyRemap, 0, len(body.Slots))
		for _, s := range body.Slots {
			m, err := remapSlot(s)
			if err != nil || seen[s[0]] {
				reply(w, nil, errRefused)
				return
			}
			seen[s[0]] = true
			maps = append(maps, m)
		}
		reply(w, nil, a.with(func(d *aula.Device) error {
			if body.Layer == "fn" {
				return d.SetFnKeyRemap(maps)
			}
			return d.SetKeyRemap(maps)
		}))
	})

	api("POST /api/clock", false, func(w http.ResponseWriter, r *http.Request) {
		reply(w, nil, a.with(func(d *aula.Device) error { return d.SyncClock(time.Now()) }))
	})

	// Reset to defaults: clear both remap layers, factory lighting, set the clock.
	api("POST /api/reset", false, func(w http.ResponseWriter, r *http.Request) {
		def := aula.LightingConfig{Mode: aula.ModeRolling, R: 10, G: 132, B: 255, Brightness: 5, Speed: 3, Colorful: true}
		reply(w, nil, a.with(func(d *aula.Device) error {
			if err := d.ResetKeyRemap(); err != nil {
				return err
			}
			if err := d.ResetFnKeyRemap(); err != nil {
				return err
			}
			if err := d.SetLighting(def); err != nil {
				return err
			}
			return d.SyncClock(time.Now())
		}))
	})

	api("POST /api/lcd", false, func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Content-Type") != "application/octet-stream" {
			reply(w, nil, errors.New("that request wasn't understood"))
			return
		}
		if _, _, present, screen := detect(false); !present || !screen {
			reply(w, nil, errors.New("the keyboard's screen wasn't found. Check the USB cable, then try again"))
			return
		}
		limit := (headerBytes + maxFrames*frameBytes + pageBytes - 1) / pageBytes * pageBytes
		buf, err := io.ReadAll(http.MaxBytesReader(w, r.Body, int64(limit)))
		if err != nil {
			reply(w, nil, fmt.Errorf("refused: more than %d frames could damage the keyboard's screen menus", maxFrames))
			return
		}
		if err := checkLCD(buf); err != nil {
			reply(w, nil, err)
			return
		}
		a.sent.Store(0)
		a.total.Store(int64(len(buf) / pageBytes))
		reply(w, nil, a.with(func(d *aula.Device) error {
			return d.UploadLCDImage(buf, 1, func(s, t int) { a.sent.Store(int64(s)) })
		}))
	})

	// Set the keyboard clock each time you sign in to Windows (runs this exe with --sync-clock).
	api("GET /api/autostart", false, func(w http.ResponseWriter, r *http.Request) {
		_, on := winutil.GetString(runKey, appID)
		reply(w, map[string]bool{"on": on}, nil)
	})
	api("POST /api/autostart", false, func(w http.ResponseWriter, r *http.Request) {
		var body struct{ On bool }
		if err := decode(w, r, &body); err != nil {
			reply(w, nil, err)
			return
		}
		if !body.On {
			reply(w, nil, winutil.DeleteValue(runKey, appID))
			return
		}
		exe, err := os.Executable()
		if err != nil {
			reply(w, nil, err)
			return
		}
		reply(w, nil, winutil.SetString(runKey, appID, `"`+exe+`" --sync-clock`))
	})

	api("GET /api/progress", false, func(w http.ResponseWriter, r *http.Request) {
		reply(w, map[string]int64{"sent": a.sent.Load(), "total": a.total.Load()}, nil)
	})

	return mux
}

// cspFor pins script execution to the exact inline script shipped in the app.
func cspFor(page []byte) string {
	var hashes []string
	rest := page
	for {
		i := bytes.Index(rest, []byte("<script>"))
		if i < 0 {
			break
		}
		rest = rest[i+len("<script>"):]
		j := bytes.Index(rest, []byte("</script>"))
		if j < 0 {
			break
		}
		sum := sha256.Sum256(rest[:j])
		hashes = append(hashes, "'sha256-"+base64.StdEncoding.EncodeToString(sum[:])+"'")
		rest = rest[j:]
	}
	return "default-src 'none'; script-src " + strings.Join(hashes, " ") +
		"; style-src 'unsafe-inline'; img-src data: blob:; connect-src 'self'; form-action 'none'; base-uri 'none'; frame-ancestors 'none'"
}

func dataDir() string {
	base := os.Getenv("LOCALAPPDATA")
	if base == "" {
		base = os.TempDir()
	}
	d := filepath.Join(base, "F108Studio")
	os.MkdirAll(d, 0o700)
	return d
}

func findBrowser() string {
	var c []string
	for _, env := range []string{"ProgramFiles(x86)", "ProgramFiles", "LOCALAPPDATA"} {
		if b := os.Getenv(env); b != "" {
			c = append(c, filepath.Join(b, `Microsoft\Edge\Application\msedge.exe`),
				filepath.Join(b, `Google\Chrome\Application\chrome.exe`))
		}
	}
	for _, p := range c {
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}
	return ""
}

// openWindow shows the UI in a chromeless app window with its own private
// profile, and returns the window process (nil when no Edge/Chrome was found).
func openWindow(url string) *exec.Cmd {
	b := findBrowser()
	if b == "" {
		alert("F108 Studio needs Microsoft Edge, which comes with Windows. Please reinstall or update Microsoft Edge and try again.")
		return nil
	}
	x, y, ww, wh := windowRect()
	cmd := exec.Command(b, "--app="+url,
		"--user-data-dir="+filepath.Join(dataDir(), "window"),
		fmt.Sprintf("--window-size=%d,%d", ww, wh), fmt.Sprintf("--window-position=%d,%d", x, y), "--no-first-run", "--no-default-browser-check",
		"--disable-sync", "--disable-extensions", "--disable-background-networking",
		"--disable-component-update", "--disable-default-apps", "--disable-features=Translate,msEdgeSidebarV2,msShowHubAppsAndDiscover")
	if cmd.Start() != nil {
		alert("F108 Studio couldn't open its window.")
		return nil
	}
	return cmd
}

// windowRect picks a window that fits the usable screen area (taskbar excluded):
// most of a small laptop screen, a comfortable size on a big monitor, centred.
func windowRect() (x, y, w, h int) {
	sx, sy, sw, sh, ok := winutil.WorkArea()
	if !ok || sw < 200 || sh < 200 {
		return 80, 60, 1280, 820
	}
	fit := func(avail, want, lo int) int {
		v := min(avail*88/100, want)
		return min(max(v, lo), avail)
	}
	w, h = fit(sw, 1440, 760), fit(sh, 900, 560)
	return sx + (sw-w)/2, sy + (sh-h)/2, w, h
}

func alert(msg string) { winutil.Box(appID, msg, winutil.IconInfo) }

// existing checks whether a real F108 Studio already serves on the port.
func existing(port int, token string) bool {
	req, _ := http.NewRequest("GET", fmt.Sprintf("http://127.0.0.1:%d/api/ping", port), nil)
	req.Host = fmt.Sprintf("127.0.0.1:%d", port)
	req.Header.Set("X-Token", token)
	c := http.Client{Timeout: 2 * time.Second}
	res, err := c.Do(req)
	if err != nil {
		return false
	}
	defer res.Body.Close()
	var v map[string]string
	return res.StatusCode == 200 && json.NewDecoder(io.LimitReader(res.Body, 1024)).Decode(&v) == nil && v["app"] == appID
}

// syncClockOnly runs at Windows sign-in: wait for the keyboard, set its
// clock, and exit. No window, no server, nothing else is sent.
func syncClockOnly() {
	for i := 0; i < 45; i++ {
		if identify() == nil {
			if d, err := aula.Open(); err == nil {
				d.SyncClock(time.Now())
				d.Close()
			}
			return
		}
		time.Sleep(2 * time.Second)
	}
}

func main() {
	winutil.HardenDLLSearch()
	for _, arg := range os.Args[1:] {
		if arg == "--sync-clock" {
			syncClockOnly()
			return
		}
	}
	sessionFile := filepath.Join(dataDir(), "session")

	ln, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", preferredPort))
	if err != nil {
		// Already running? Only reuse it if it proves it is F108 Studio.
		if raw, rerr := os.ReadFile(sessionFile); rerr == nil {
			tok := strings.TrimSpace(string(raw))
			if len(tok) == 32 && existing(preferredPort, tok) {
				openWindow(fmt.Sprintf("http://127.0.0.1:%d/?t=%s", preferredPort, tok))
				return
			}
		}
		// Something else holds the port: use a private random one instead.
		if ln, err = net.Listen("tcp", "127.0.0.1:0"); err != nil {
			alert("F108 Studio couldn't start: " + err.Error())
			return
		}
	}
	port := ln.Addr().(*net.TCPAddr).Port

	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		alert("F108 Studio couldn't start securely.")
		return
	}
	a := &app{token: hex.EncodeToString(b), host: fmt.Sprintf("127.0.0.1:%d", port), csp: cspFor(ui)}
	a.origin = "http://" + a.host
	if port == preferredPort {
		os.WriteFile(sessionFile, []byte(a.token), 0o600)
	}
	a.lastPing.Store(time.Now().UnixMilli())

	srv := &http.Server{
		Handler:           a.routes(),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       60 * time.Second,
		WriteTimeout:      15 * time.Minute, // a full 141-frame screen upload takes a few minutes
		IdleTimeout:       60 * time.Second,
		MaxHeaderBytes:    16 << 10,
	}
	go srv.Serve(ln)

	win := openWindow(fmt.Sprintf("http://%s/?t=%s", a.host, a.token))
	if win == nil {
		return
	}
	exited := make(chan struct{})
	go func() {
		win.Wait()
		close(exited)
	}()

	// Quit only when the window is really gone: its process has ended and the
	// page has gone quiet. A minimised or paused window never stops the engine,
	// so the app never needs reopening. (If Edge handed the window to another
	// process, wait for a long silence instead.)
	opened := time.Now()
	for range time.Tick(time.Second) {
		quiet := time.Now().UnixMilli() - a.lastPing.Load()
		ended := false
		select {
		case <-exited:
			ended = true
		default:
		}
		handedOff := ended && time.Since(opened) < 10*time.Second
		if ended && ((!handedOff && quiet > 5000) || (handedOff && quiet > 10*60*1000) || (a.bye.Load() > a.lastPing.Load()-1500 && quiet > 3000)) {
			a.mu.Lock() // never quit halfway through a keyboard write or screen upload
			if a.dev != nil {
				a.dev.Close()
			}
			if port == preferredPort {
				os.Remove(sessionFile)
			}
			return
		}
	}
}
