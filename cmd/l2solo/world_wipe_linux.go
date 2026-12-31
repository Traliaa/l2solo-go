package main

import (
	"encoding/json"
	"os"
	"syscall"
)

const wipeProofPath = "/run/l2solo-world-wipe.json"

// No RPC, directory ACL or access to the game user's credentials. Reinstall
// the attestation after a reboot or login-worker replacement.
func wipeProbe(id int32, database, role string, recovery bool) func() bool {
	var first wipeAttestation
	return func() bool {
		info, err := os.Lstat(wipeProofPath)
		if err != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0022 != 0 || info.Size() > 4096 {
			return false
		}
		st, ok := info.Sys().(*syscall.Stat_t)
		if !ok || st.Uid != 0 {
			return false
		}
		data, err := os.ReadFile(wipeProofPath)
		var a wipeAttestation
		if err != nil || json.Unmarshal(data, &a) != nil || a.Database != database || role == "" || (recovery && role != a.Owner) || (!recovery && role != a.Role) {
			return false
		}
		if first.Inode != "" && first != a {
			return false
		}
		first = a
		f, err := os.Open("/proc/net/unix")
		if err != nil {
			return false
		}
		absent := a.absent(f, id)
		return f.Close() == nil && absent
	}
}
