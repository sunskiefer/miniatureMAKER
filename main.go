// miniatureMaker - make miniatures (tiles) of images for plugins on the MPC OS and copy them to the plugin folder.
// (c) L'Cronx. Licence: PolyForm Noncommercial 1.0.0 (see LICENSE.md). Free to use, not for sale.
// Credit: the tile mechanism (a PNG at <plugin folder>/Plugin Skins/browser_images/soundsmode.png) was found and
// documented by Open MPC (github.com/open-mpc/mpc-vst-plugins, docs/NOTES.md).
//
// One program, nothing to install. It opens a page in your browser and talks SSH to the Force.
// The password is kept in memory only. Nothing is written to the Force until you press a button or drop a picture.
package main

import (
	"bytes"
	"crypto/rand"
	_ "embed"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"golang.org/x/crypto/ssh"
)

//go:embed page.html
var page string

const (
	tileW   = 270
	tileH   = 110
	tilepng = "soundsmode.png"
	bakOrig = "soundsmode.png.lcronx-orig" // the tile that was there before we replaced it
	bakNone = "soundsmode.png.lcronx-none" // marker: there was no png tile before we added ours
)

var (
	scanRoot = "/"
	token    string
	port     int
)

type forceErr string

func (e forceErr) Error() string { return string(e) }

// q single-quotes a value for the Force's shell (an apostrophe in a name stays safe).
func q(s string) string { return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'" }

type plugin struct {
	Skin       string `json:"skin"`
	Folder     string `json:"folder"`
	Name       string `json:"name"`
	W          int    `json:"w"`
	H          int    `json:"h"`
	Tile       string `json:"tile"`
	Presets    int    `json:"presets"`
	CanRestore bool   `json:"canRestore"`
}

type session struct {
	mu     sync.Mutex
	client *ssh.Client
	host   string
	known  map[string]*plugin
}

func (s *session) close() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.client != nil {
		s.client.Close()
	}
	s.client = nil
	s.known = map[string]*plugin{}
}

func (s *session) connect(host, port, user, pw string) error {
	s.close()
	if port == "" {
		port = "22"
	}
	if user == "" {
		user = "root" // the Force only asks for its IP and password
	}
	cfg := &ssh.ClientConfig{
		User: user,
		Auth: []ssh.AuthMethod{
			ssh.Password(pw),
			ssh.KeyboardInteractive(func(_, _ string, qs []string, _ []bool) ([]string, error) {
				a := make([]string, len(qs))
				for i := range a {
					a[i] = pw
				}
				return a, nil
			}),
		},
		HostKeyCallback: ssh.InsecureIgnoreHostKey(), // a Force on your own network; there is no known key to check
		Timeout:         12 * time.Second,
	}
	c, err := ssh.Dial("tcp", net.JoinHostPort(host, port), cfg)
	if err != nil {
		if strings.Contains(err.Error(), "unable to authenticate") {
			return forceErr("The Force refused the user name or password.")
		}
		return forceErr(fmt.Sprintf("Could not reach the Force at %s:%s (%v). Check the IP, and that SSH is on.", host, port, err))
	}
	s.mu.Lock()
	s.client = c
	s.host = host
	s.known = map[string]*plugin{}
	s.mu.Unlock()
	return nil
}

// run executes one command; stdin may be nil.
func (s *session) run(cmd string, stdin []byte, timeout time.Duration) (int, []byte, string, error) {
	s.mu.Lock()
	c := s.client
	s.mu.Unlock()
	if c == nil {
		return 0, nil, "", forceErr("Not connected.")
	}
	sess, err := c.NewSession()
	if err != nil {
		return 0, nil, "", forceErr("Lost the connection to the Force: " + err.Error())
	}
	defer sess.Close()
	var out, eb bytes.Buffer
	sess.Stdout = &out
	sess.Stderr = &eb
	if stdin != nil {
		sess.Stdin = bytes.NewReader(stdin)
	}
	t := time.AfterFunc(timeout, func() { sess.Close() })
	defer t.Stop()
	err = sess.Run(cmd)
	code := 0
	if err != nil {
		var ee *ssh.ExitError
		if errors.As(err, &ee) {
			code = ee.ExitStatus()
		} else if err != io.EOF {
			return 0, nil, "", forceErr("The Force did not answer: " + err.Error())
		}
	}
	return code, out.Bytes(), eb.String(), nil
}

func (s *session) test(path string) bool {
	code, _, _, err := s.run("test -f "+q(path), nil, 30*time.Second)
	return err == nil && code == 0
}

func imageSize(d []byte) (int, int, bool) {
	if len(d) >= 24 && bytes.Equal(d[:8], []byte("\x89PNG\r\n\x1a\n")) && string(d[12:16]) == "IHDR" {
		return int(binary.BigEndian.Uint32(d[16:20])), int(binary.BigEndian.Uint32(d[20:24])), true
	}
	if len(d) > 2 && d[0] == 0xFF && d[1] == 0xD8 {
		i := 2
		for i+9 < len(d) {
			if d[i] != 0xFF {
				i++
				continue
			}
			m := d[i+1]
			if m >= 0xC0 && m <= 0xCF && m != 0xC4 && m != 0xC8 && m != 0xCC {
				return int(binary.BigEndian.Uint16(d[i+7 : i+9])), int(binary.BigEndian.Uint16(d[i+5 : i+7])), true
			}
			i += 2 + int(binary.BigEndian.Uint16(d[i+2:i+4]))
		}
	}
	return 0, 0, false
}

func (s *session) scan() ([]*plugin, error) {
	_, out, _, err := s.run("find "+q(scanRoot)+" \\( -path /proc -o -path /sys -o -path /dev -o -path /run \\) -prune -o -type d -name 'Plugin Skins' -print 2>/dev/null", nil, 5*time.Minute)
	if err != nil {
		return nil, err
	}
	known := map[string]*plugin{}
	var list []*plugin
	for _, line := range strings.Split(string(out), "\n") {
		skin := strings.TrimSpace(line)
		if !strings.HasSuffix(skin, "/Plugin Skins") {
			continue
		}
		folder := strings.TrimSuffix(skin, "/Plugin Skins")
		name := folder[strings.LastIndex(folder, "/")+1:]
		bi := skin + "/browser_images/"
		hasPng, hasJpg := s.test(bi+tilepng), s.test(bi+"soundsmode.jpg")
		p := &plugin{Skin: skin, Folder: folder, Name: name, W: tileW, H: tileH}
		if hasPng || hasJpg {
			f := bi + tilepng
			p.Tile = "png"
			if !hasPng {
				f, p.Tile = bi+"soundsmode.jpg", "jpg"
			}
			// follow the size of the tile this MPC OS already shows
			if _, head, _, e := s.run("head -c 65536 "+q(f), nil, 30*time.Second); e == nil {
				if w, h, ok := imageSize(head); ok && w >= 16 && w <= 2000 && h >= 16 && h <= 2000 {
					p.W, p.H = w, h
				}
			}
		}
		if _, o, _, e := s.run("ls -1 "+q(folder+"/Presets")+" 2>/dev/null | grep -ci '\\.xpl$'", nil, 30*time.Second); e == nil {
			p.Presets, _ = strconv.Atoi(strings.TrimSpace(string(o)))
		}
		p.CanRestore = s.test(bi+bakOrig) || s.test(bi+bakNone)
		known[skin] = p
		list = append(list, p)
	}
	sort.Slice(list, func(i, j int) bool { return strings.ToLower(list[i].Name) < strings.ToLower(list[j].Name) })
	s.mu.Lock()
	s.known = known
	s.mu.Unlock()
	return list, nil
}

func (s *session) get(skin string) (*plugin, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	p := s.known[skin]
	if p == nil {
		return nil, forceErr("Unknown plugin folder. Press Scan first.")
	}
	return p, nil
}

func (s *session) readTile(skin string) (string, []byte, error) {
	if _, err := s.get(skin); err != nil {
		return "", nil, err
	}
	bi := skin + "/browser_images/"
	for _, f := range [][2]string{{tilepng, "image/png"}, {"soundsmode.jpg", "image/jpeg"}} {
		code, out, _, err := s.run("cat "+q(bi+f[0]), nil, 60*time.Second)
		if err == nil && code == 0 && len(out) > 0 {
			return f[1], out, nil
		}
	}
	return "", nil, nil
}

func (s *session) send(skin string, data []byte) error {
	p, err := s.get(skin)
	if err != nil {
		return err
	}
	if len(data) < 24 || !bytes.Equal(data[:8], []byte("\x89PNG\r\n\x1a\n")) || string(data[12:16]) != "IHDR" {
		return forceErr("That is not a PNG file.")
	}
	w, h, _ := imageSize(data)
	if w != p.W || h != p.H {
		return forceErr(fmt.Sprintf("The tile must be %dx%d pixels, this one is %dx%d.", p.W, p.H, w, h))
	}
	if len(data) > 2_000_000 {
		return forceErr("Tile file is unexpectedly large.")
	}
	bi := skin + "/browser_images"
	run := func(cmd string, in []byte) (int, string, error) {
		c, _, e, err := s.run(cmd, in, 120*time.Second)
		return c, e, err
	}
	if c, e, err := run("mkdir -p "+q(bi), nil); err != nil || c != 0 {
		return forceErr("Could not create the folder on the Force: " + strings.TrimSpace(e))
	}
	hadPng := s.test(bi + "/" + tilepng)
	hasBak := s.test(bi+"/"+bakOrig) || s.test(bi+"/"+bakNone)
	if !hasBak {
		var cmd string
		if hadPng {
			cmd = "cp -p " + q(bi+"/"+tilepng) + " " + q(bi+"/"+bakOrig)
		} else {
			cmd = "touch " + q(bi+"/"+bakNone)
		}
		if c, e, err := run(cmd, nil); err != nil || c != 0 {
			return forceErr("Backup failed, nothing was changed: " + strings.TrimSpace(e))
		}
	}
	tmp := bi + "/.lcronx-upload.tmp"
	if c, e, err := run("cat > "+q(tmp), data); err != nil || c != 0 {
		return forceErr("Writing to the Force failed: " + strings.TrimSpace(e))
	}
	if c, e, err := run(fmt.Sprintf(`test "$(wc -c < %s)" -eq %d && mv -f %s %s`, q(tmp), len(data), q(tmp), q(bi+"/"+tilepng)), nil); err != nil || c != 0 {
		run("rm -f "+q(tmp), nil)
		return forceErr("The file did not arrive whole, the old tile is untouched. " + strings.TrimSpace(e))
	}
	s.mu.Lock()
	p.Tile, p.CanRestore = "png", true
	s.mu.Unlock()
	return nil
}

func (s *session) restore(skin string) (string, error) {
	p, err := s.get(skin)
	if err != nil {
		return "", err
	}
	bi := skin + "/browser_images"
	if s.test(bi + "/" + bakOrig) {
		if c, e, err := func() (int, string, error) {
			c, _, e, err := s.run("mv -f "+q(bi+"/"+bakOrig)+" "+q(bi+"/"+tilepng), nil, 60*time.Second)
			return c, e, err
		}(); err != nil || c != 0 {
			return "", forceErr("Restore failed: " + strings.TrimSpace(e))
		}
		s.run("rm -f "+q(bi+"/"+bakNone), nil, 60*time.Second)
		s.mu.Lock()
		p.CanRestore = false
		s.mu.Unlock()
		return "The original tile is back.", nil
	}
	if s.test(bi + "/" + bakNone) {
		if c, _, e, err := s.run("rm -f "+q(bi+"/"+tilepng)+" "+q(bi+"/"+bakNone), nil, 60*time.Second); err != nil || c != 0 {
			return "", forceErr("Restore failed: " + strings.TrimSpace(e))
		}
		s.mu.Lock()
		p.CanRestore, p.Tile = false, ""
		s.mu.Unlock()
		return "My tile is removed; the plugin shows its folder tile again, as before.", nil
	}
	return "", forceErr("There is no backup for this plugin, so nothing to restore.")
}

var sess = &session{known: map[string]*plugin{}}

func writeJSON(w http.ResponseWriter, code int, v any) {
	b, _ := json.Marshal(v)
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(code)
	w.Write(b)
}

func hostOK(r *http.Request) bool {
	h := strings.ToLower(r.Host)
	return h == fmt.Sprintf("127.0.0.1:%d", port) || h == fmt.Sprintf("localhost:%d", port)
}

func str(m map[string]any, k string) string {
	switch v := m[k].(type) {
	case string:
		return v
	case float64:
		return strconv.Itoa(int(v))
	}
	return ""
}

func route(path string, b map[string]any) (any, error) {
	switch path {
	case "/api/connect":
		if err := sess.connect(strings.TrimSpace(str(b, "host")), strings.TrimSpace(str(b, "port")), strings.TrimSpace(str(b, "user")), str(b, "password")); err != nil {
			return nil, err
		}
		return map[string]any{"ok": true, "host": sess.host}, nil
	case "/api/disconnect":
		sess.close()
		return map[string]any{"ok": true}, nil
	case "/api/scan":
		l, err := sess.scan()
		if err != nil {
			return nil, err
		}
		if l == nil {
			l = []*plugin{}
		}
		return map[string]any{"plugins": l}, nil
	case "/api/tile":
		mime, data, err := sess.readTile(str(b, "skin"))
		if err != nil {
			return nil, err
		}
		if data == nil {
			return map[string]any{"none": true}, nil
		}
		return map[string]any{"mime": mime, "data": base64.StdEncoding.EncodeToString(data)}, nil
	case "/api/send":
		data, err := base64.StdEncoding.DecodeString(str(b, "png"))
		if err != nil {
			return nil, forceErr("The picture was not received properly.")
		}
		if err := sess.send(str(b, "skin"), data); err != nil {
			return nil, err
		}
		return map[string]any{"ok": true}, nil
	case "/api/restore":
		m, err := sess.restore(str(b, "skin"))
		if err != nil {
			return nil, err
		}
		return map[string]any{"ok": true, "message": m}, nil
	}
	return nil, forceErr("Unknown request.")
}

func handler(w http.ResponseWriter, r *http.Request) {
	if !hostOK(r) {
		writeJSON(w, 403, map[string]string{"error": "bad host"})
		return
	}
	if r.Method == "GET" {
		if r.URL.Path == "/" && r.URL.Query().Get("t") == token {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.Header().Set("Cache-Control", "no-store")
			io.WriteString(w, strings.ReplaceAll(page, "__TOKEN__", token))
			return
		}
		writeJSON(w, 404, map[string]string{"error": "not found"})
		return
	}
	if r.Method != "POST" || r.Header.Get("X-Token") != token {
		writeJSON(w, 403, map[string]string{"error": "forbidden"})
		return
	}
	body, err := io.ReadAll(io.LimitReader(r.Body, 5_000_001))
	if err != nil || len(body) > 5_000_000 {
		writeJSON(w, 413, map[string]string{"error": "too large"})
		return
	}
	var b map[string]any
	if len(body) > 0 {
		if json.Unmarshal(body, &b) != nil {
			writeJSON(w, 400, map[string]string{"error": "bad request"})
			return
		}
	}
	if b == nil {
		b = map[string]any{}
	}
	res, err := route(r.URL.Path, b)
	if err != nil {
		writeJSON(w, 200, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, 200, res)
}

func openBrowser(url string) {
	var c *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		c = exec.Command("rundll32", "url.dll,FileProtocolHandler", url)
	case "darwin":
		c = exec.Command("open", url)
	default:
		c = exec.Command("xdg-open", url)
	}
	c.Start()
}

func main() {
	noBrowser := flag.Bool("no-browser", false, "do not open the browser automatically")
	flag.StringVar(&scanRoot, "scan-root", "/", "folder on the Force to search (default: everything)")
	fixedPort := flag.Int("port", 0, "port to listen on (default: any free one)")
	flag.Parse()
	tb := make([]byte, 24)
	rand.Read(tb)
	token = base64.RawURLEncoding.EncodeToString(tb)
	ln, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", *fixedPort))
	if err != nil {
		fmt.Println("Could not start:", err)
		os.Exit(1)
	}
	port = ln.Addr().(*net.TCPAddr).Port
	url := fmt.Sprintf("http://127.0.0.1:%d/?t=%s", port, token)
	fmt.Println("miniatureMaker is running. If your browser does not open by itself, open this address:")
	fmt.Println("  " + url)
	fmt.Println("Close this window to stop.")
	if !*noBrowser {
		time.AfterFunc(600*time.Millisecond, func() { openBrowser(url) })
	}
	srv := &http.Server{Handler: http.HandlerFunc(handler)}
	srv.Serve(ln)
	sess.close()
}
