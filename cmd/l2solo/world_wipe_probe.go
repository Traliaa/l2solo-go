package main

import (
	"bufio"
	"io"
	"path/filepath"
	"strconv"
	"strings"
)

// /proc/net/unix is scoped to the reader's network namespace. The root
// installer pinned the login worker's listening inode, not just its name.
// Worker sockets exist before data loading and until the process shuts down.
type wipeAttestation struct {
	Database  string
	Role      string
	Owner     string
	Directory string
	Inode     string
}

func (a wipeAttestation) absent(r io.Reader, id int32) bool {
	if id < 1 || id > 255 || !filepath.IsAbs(a.Directory) || filepath.Clean(a.Directory) != a.Directory {
		return false
	}
	inode, err := strconv.ParseUint(a.Inode, 10, 64)
	if err != nil || inode == 0 {
		return false
	}
	login := filepath.Join(a.Directory, "0.sock")
	world := "/" + strconv.Itoa(int(id)) + ".sock"
	scan := bufio.NewScanner(r)
	if !scan.Scan() || !strings.HasPrefix(scan.Text(), "Num") {
		return false
	}
	seen := false
	for scan.Scan() {
		f := strings.Fields(scan.Text())
		if len(f) < 7 {
			return false
		}
		if len(f) == 7 {
			continue
		}
		path := strings.Join(f[7:], " ")
		// Reject even an orphan from an older runtime directory.
		if strings.HasSuffix(path, world) && (strings.HasPrefix(filepath.Base(filepath.Dir(path)), "l2-") || path == filepath.Join(a.Directory, world)) {
			return false
		}
		if path != login || f[3] != "00010000" {
			continue
		}
		if seen || f[4] != "0001" || f[5] != "01" || f[6] != a.Inode {
			return false
		}
		seen = true
	}
	return seen && scan.Err() == nil
}
