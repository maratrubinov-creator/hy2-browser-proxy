// hy2host is a native-messaging host: it lets a browser extension start and
// stop a local sing-box core and get back a loopback SOCKS5 endpoint.
//
// Protocol (JSON, one object per frame):
//
//	{"id":1,"cmd":"ping"}                         -> {"id":1,"ok":true,"version":"..."}
//	{"id":2,"cmd":"start","profile":{...}}        -> {"id":2,"ok":true,"listen":{host,port,username,password}}
//	{"id":3,"cmd":"stop"}                         -> {"id":3,"ok":true}
//	{"id":4,"cmd":"status"}                       -> {"id":4,"ok":true,"running":bool}
//
// Asynchronous event: {"event":"core_exited","error":"..."}
package main

import (
	"encoding/json"
	"io"
	"log"
	"os"
	"path/filepath"
	"runtime"
)

const version = "0.1.0"

func init() {
	// See core_linux.go: keep the main goroutine on one thread for Pdeathsig.
	runtime.LockOSThread()
}

const maxLogSize = 1 << 20

// openLog sends the host's and the core's output to a file, because the
// browser swallows a native host's stderr. Path: $HY2_LOG, else
// hy2host.log next to the executable. Falls back to stderr.
func openLog() io.Writer {
	path := os.Getenv("HY2_LOG")
	if path == "" {
		exe, err := os.Executable()
		if err != nil {
			return os.Stderr
		}
		path = filepath.Join(filepath.Dir(exe), "hy2host.log")
	}
	flags := os.O_CREATE | os.O_WRONLY | os.O_APPEND
	if st, err := os.Stat(path); err == nil && st.Size() > maxLogSize {
		flags = os.O_CREATE | os.O_WRONLY | os.O_TRUNC
	}
	f, err := os.OpenFile(path, flags, 0o600)
	if err != nil {
		return os.Stderr
	}
	return f
}

type request struct {
	ID      any      `json:"id"`
	Cmd     string   `json:"cmd"`
	Profile *Profile `json:"profile"`
}

func errResp(id any, msg string) map[string]any {
	return map[string]any{"id": id, "ok": false, "error": msg}
}

func handle(req request, core *Core, w *writer) map[string]any {
	switch req.Cmd {
	case "ping":
		return map[string]any{"id": req.ID, "ok": true, "version": version}
	case "start":
		if req.Profile == nil {
			return errResp(req.ID, "profile is required")
		}
		l, err := core.Start(*req.Profile, func(err error) {
			ev, _ := json.Marshal(map[string]any{"event": "core_exited", "error": err.Error()})
			_ = w.sendRaw(ev)
		})
		if err != nil {
			return errResp(req.ID, err.Error())
		}
		return map[string]any{"id": req.ID, "ok": true, "listen": l}
	case "stop":
		core.Stop()
		return map[string]any{"id": req.ID, "ok": true}
	case "status":
		return map[string]any{"id": req.ID, "ok": true, "running": core.Running()}
	default:
		return errResp(req.ID, "unknown command: "+req.Cmd)
	}
}

func main() {
	lw := openLog()
	log.SetOutput(lw)
	childLog = lw
	log.SetPrefix("hy2host: ")
	log.SetFlags(log.LstdFlags)
	log.Printf("started, version %s, pid %d", version, os.Getpid())

	w := &writer{w: os.Stdout}
	core := &Core{}
	defer core.Stop()

	for {
		frame, err := readFrame(os.Stdin)
		if err != nil {
			if err != io.EOF {
				log.Printf("read: %v", err)
			}
			return // browser closed the pipe: shut down the core and exit
		}
		var req request
		var resp map[string]any
		if err := json.Unmarshal(frame, &req); err != nil {
			resp = errResp(nil, "bad json: "+err.Error())
		} else {
			resp = handle(req, core, w)
		}
		data, _ := json.Marshal(resp)
		if err := w.sendRaw(data); err != nil {
			log.Printf("write: %v", err)
			return
		}
	}
}
