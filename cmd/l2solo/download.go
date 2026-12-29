package main

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Serve only release archives from the operator-managed directory outside web/dist.
func (a *console) download(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("archive")
	if a.releaseDir == "" || (name != "Solo746-Windows.zip" && name != "Interlude-C6.zip" && name != "Interlude-Mac.zip") {
		http.NotFound(w, r)
		return
	}
	serveArchive(w, r, a.releaseDir, name)
}

func serveArchive(w http.ResponseWriter, r *http.Request, dir, name string) {
	path := filepath.Join(dir, name)
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || info.Size() == 0 {
		http.NotFound(w, r)
		return
	}
	file, err := os.Open(path)
	if err != nil {
		w.WriteHeader(http.StatusServiceUnavailable)
		return
	}
	defer func() { _ = file.Close() }()
	opened, err := file.Stat()
	if err != nil || !os.SameFile(info, opened) {
		w.WriteHeader(http.StatusServiceUnavailable)
		return
	}
	if strings.Contains(r.Header.Get("Range"), ",") {
		w.WriteHeader(http.StatusRequestedRangeNotSatisfiable)
		return
	}
	// The panel's 12 s write deadline is too short for the full client.
	if r.Method == http.MethodGet {
		timeout := 2 * time.Minute
		if name == "Interlude-C6.zip" || name == "HighFive-5.zip" || strings.HasPrefix(name, "Patch-") {
			timeout = 2 * time.Hour
		}
		if err := http.NewResponseController(w).SetWriteDeadline(time.Now().Add(timeout)); err != nil {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
	}
	if strings.HasSuffix(name, ".json") {
		w.Header().Set("Content-Type", "application/json")
	} else {
		w.Header().Set("Content-Type", "application/zip")
	}
	w.Header().Set("Content-Disposition", "attachment; filename="+name)
	http.ServeContent(w, r, name, opened.ModTime(), file)
}
