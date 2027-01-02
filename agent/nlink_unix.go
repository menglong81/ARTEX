//go:build unix

package agent

import (
	"os"
	"syscall"
)

// hardLinked reports whether the file has more than one link. A hard link inside
// the run directory can alias a file outside it while looking like a regular
// entry, so deterministic ingestion refuses it.
func hardLinked(fi os.FileInfo) bool {
	st, ok := fi.Sys().(*syscall.Stat_t)
	return ok && st.Nlink > 1
}
