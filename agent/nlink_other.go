//go:build !unix

package agent

import "os"

func hardLinked(fi os.FileInfo) bool { return false }
