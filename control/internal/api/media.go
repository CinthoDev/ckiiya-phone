package api

import (
	"bufio"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/CinthoDev/ckiiya-phone/control/internal/asterisk"
	"github.com/CinthoDev/ckiiya-phone/control/internal/store"
)

// ---- prompts ----

func (s *Server) uploadPrompt(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 64<<20)
	if err := r.ParseMultipartForm(8 << 20); err != nil {
		writeErr(w, 400, "upload a WAV file of at most 64 MB")
		return
	}
	defer r.MultipartForm.RemoveAll()
	f, hdr, err := r.FormFile("file")
	if err != nil {
		writeErr(w, 400, "no file in the upload")
		return
	}
	defer f.Close()
	raw, err := io.ReadAll(f)
	if err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	pcm, ms, err := asterisk.ToTelephoneWAV(raw, 600)
	if err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	name := strings.TrimSpace(r.FormValue("name"))
	if name == "" {
		name = strings.TrimSuffix(filepath.Base(hdr.Filename), filepath.Ext(hdr.Filename))
	}
	p := store.Prompt{Base: store.Base{Name: name}, DurationMS: ms}
	if m := cleanName(&p.Name); m != "" {
		writeErr(w, 400, m)
		return
	}
	if err := s.App.Store.Save(store.KindPrompt, &p); err != nil {
		respond(w, nil, err)
		return
	}
	dst := s.App.Paths.PromptFile(p.ID) + ".wav"
	if err := os.WriteFile(dst+".tmp", pcm, 0o640); err == nil {
		err = os.Rename(dst+".tmp", dst)
	}
	if err != nil {
		s.App.Store.Delete(store.KindPrompt, p.ID)
		writeErr(w, 500, err.Error())
		return
	}
	writeJSON(w, 200, map[string]any{"item": p})
}

func (s *Server) deletePromptFile(id int64) {
	os.Remove(s.App.Paths.PromptFile(id) + ".wav")
}

func (s *Server) promptAudio(w http.ResponseWriter, r *http.Request) {
	id := pathID(r)
	if _, err := store.Get[store.Prompt](s.App.Store, store.KindPrompt, id); err != nil {
		respond(w, nil, err)
		return
	}
	serveWAV(w, r, s.App.Paths.PromptFile(id)+".wav")
}

func serveWAV(w http.ResponseWriter, r *http.Request, path string) {
	f, err := os.Open(path)
	if err != nil {
		writeErr(w, 404, "audio file not found")
		return
	}
	defer f.Close()
	fi, err := f.Stat()
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	w.Header().Set("Content-Type", "audio/wav")
	w.Header().Set("Cache-Control", "private, no-store")
	if r.URL.Query().Get("download") == "1" {
		w.Header().Set("Content-Disposition", "attachment; filename="+filepath.Base(path))
	}
	http.ServeContent(w, r, "", fi.ModTime(), f)
}

// ---- voicemail ----

var (
	boxRe     = regexp.MustCompile(`^[0-9]{2,6}$`)
	msgRe     = regexp.MustCompile(`^msg[0-9]{4}$`)
	vmFolders = []string{"INBOX", "Old", "Urgent", "Work", "Family", "Friends"}
)

type vmBox struct {
	Number string `json:"number"`
	Name   string `json:"name"`
	New    int    `json:"new"`
	Old    int    `json:"old"`
}

type vmMessage struct {
	Folder   string `json:"folder"`
	ID       string `json:"id"`
	CallerID string `json:"callerid"`
	OrigTime int64  `json:"origtime"`
	Duration int    `json:"duration"`
}

func (s *Server) listMessages(box string) []vmMessage {
	out := []vmMessage{}
	for _, folder := range vmFolders {
		dir := filepath.Join(s.App.Paths.Voicemail(), box, folder)
		entries, _ := os.ReadDir(dir)
		for _, e := range entries {
			name := strings.TrimSuffix(e.Name(), ".txt")
			if !strings.HasSuffix(e.Name(), ".txt") || !msgRe.MatchString(name) {
				continue
			}
			m := vmMessage{Folder: folder, ID: name}
			if f, err := os.Open(filepath.Join(dir, e.Name())); err == nil {
				sc := bufio.NewScanner(f)
				for sc.Scan() {
					k, v, ok := strings.Cut(sc.Text(), "=")
					if !ok {
						continue
					}
					switch k {
					case "callerid":
						m.CallerID = v
					case "origtime":
						m.OrigTime, _ = strconv.ParseInt(v, 10, 64)
					case "duration":
						m.Duration, _ = strconv.Atoi(v)
					}
				}
				f.Close()
			}
			out = append(out, m)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].OrigTime > out[j].OrigTime })
	return out
}

func (s *Server) voicemailBoxes(w http.ResponseWriter, r *http.Request) {
	exts, err := store.List[store.Extension](s.App.Store, store.KindExtension)
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	out := []vmBox{}
	for _, e := range exts {
		if !e.VMEnabled {
			continue
		}
		b := vmBox{Number: e.Number, Name: e.Name}
		for _, m := range s.listMessages(e.Number) {
			if m.Folder == "INBOX" || m.Folder == "Urgent" {
				b.New++
			} else {
				b.Old++
			}
		}
		out = append(out, b)
	}
	writeJSON(w, 200, out)
}

func (s *Server) voicemailMessages(w http.ResponseWriter, r *http.Request) {
	box := r.PathValue("box")
	if !boxRe.MatchString(box) {
		writeErr(w, 400, "bad mailbox")
		return
	}
	writeJSON(w, 200, s.listMessages(box))
}

func (s *Server) vmPath(r *http.Request) (string, bool) {
	box, folder, msg := r.PathValue("box"), r.PathValue("folder"), r.PathValue("msg")
	ok := boxRe.MatchString(box) && msgRe.MatchString(msg)
	known := false
	for _, f := range vmFolders {
		known = known || f == folder
	}
	if !ok || !known {
		return "", false
	}
	return filepath.Join(s.App.Paths.Voicemail(), box, folder, msg), true
}

func (s *Server) voicemailAudio(w http.ResponseWriter, r *http.Request) {
	p, ok := s.vmPath(r)
	if !ok {
		writeErr(w, 400, "bad message")
		return
	}
	serveWAV(w, r, p+".wav")
}

func (s *Server) voicemailDelete(w http.ResponseWriter, r *http.Request) {
	p, ok := s.vmPath(r)
	if !ok {
		writeErr(w, 400, "bad message")
		return
	}
	if _, err := os.Stat(p + ".txt"); err != nil {
		writeErr(w, 404, "message not found")
		return
	}
	matches, _ := filepath.Glob(p + ".*")
	for _, m := range matches {
		os.Remove(m)
	}
	// Update the message-waiting light on the phones.
	s.App.AMI.Action(asterisk.Msg{"Action": "VoicemailRefresh", "Context": "default", "Mailbox": r.PathValue("box")})
	writeJSON(w, 200, map[string]bool{"ok": true})
}

// ---- recordings ----

func (s *Server) recordingAudio(w http.ResponseWriter, r *http.Request) {
	rel := r.URL.Query().Get("path")
	p, ok := s.App.RecordingPath(rel)
	if !ok || !s.App.Store.RecordingKnown(rel) {
		writeErr(w, 404, "recording not found")
		return
	}
	serveWAV(w, r, p)
}

var _ = fmt.Sprintf
