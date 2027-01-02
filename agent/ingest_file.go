package agent

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// fact source labels used by deterministic scanner ingestion. They mirror the
// labels the BaaRai parser assigned; this tree records facts without persisting
// the label yet, but the parser-level provenance stays explicit and testable.
const (
	factSourceToolOutput      = "tool_output"
	factSourceThirdPartyIntel = "third_party_intel"
)

// openIngestOutput opens a scanner-generated file relative to the agent run's
// working directory. Absolute paths, "..", symlink components and non-regular
// files are refused; maxBytes > 0 caps the file size. The run directory is the
// boundary: agents may only ingest outputs they produced in their own workdir.
func openIngestOutput(root, rel string, maxBytes int64) (*os.File, error) {
	if strings.TrimSpace(root) == "" {
		return nil, errors.New("no working directory for this run: the output file cannot be located")
	}
	if strings.TrimSpace(rel) == "" {
		return nil, errors.New("path is required")
	}
	if filepath.IsAbs(rel) {
		return nil, errors.New("path must be relative to your working directory")
	}
	// Refuse any ".." component, even one that would clean back inside the root
	// (sub/../ok.xml): the tool contract asks for a plain relative path.
	for _, part := range strings.FieldsFunc(rel, func(r rune) bool { return r == '/' || r == '\\' }) {
		if part == ".." {
			return nil, errors.New("path must not contain ..")
		}
	}
	clean := filepath.Clean(rel)
	if clean == "." || clean == ".." || strings.HasPrefix(clean, ".."+string(os.PathSeparator)) {
		return nil, errors.New("path must stay inside your working directory")
	}
	absRoot, err := filepath.Abs(root)
	if err != nil {
		return nil, fmt.Errorf("working directory: %w", err)
	}
	realRoot, err := filepath.EvalSymlinks(absRoot)
	if err != nil {
		return nil, fmt.Errorf("working directory: %w", err)
	}
	r, err := os.OpenRoot(realRoot)
	if err != nil {
		return nil, fmt.Errorf("working directory: %w", err)
	}
	defer r.Close()

	// Refuse every symlink component (including ones that stay inside the root)
	// and any non-regular final target (FIFO, device, directory).
	cur := ""
	parts := strings.Split(filepath.ToSlash(clean), "/")
	for i, part := range parts {
		if part == "" || part == "." {
			continue
		}
		if cur == "" {
			cur = part
		} else {
			cur += "/" + part
		}
		fi, lerr := r.Lstat(cur)
		if lerr != nil {
			return nil, lerr
		}
		if fi.Mode()&os.ModeSymlink != 0 {
			return nil, errors.New("symlinks are not allowed")
		}
		if i == len(parts)-1 {
			if !fi.Mode().IsRegular() {
				return nil, errors.New("path is not a regular file")
			}
			if hardLinked(fi) {
				return nil, errors.New("hard-linked files are not allowed")
			}
		}
	}
	f, err := r.Open(clean)
	if err != nil {
		return nil, err
	}
	st, err := f.Stat()
	switch {
	case err != nil || !st.Mode().IsRegular():
		err = errors.New("path is not a regular file")
	case maxBytes > 0 && st.Size() > maxBytes:
		err = fmt.Errorf("file is %d bytes, over the %d byte cap", st.Size(), maxBytes)
	}
	if err != nil {
		f.Close()
		return nil, err
	}
	return f, nil
}

// openScanOutput is the scanner helper with the ingest file-size cap applied.
func openScanOutput(root, rel string) (*os.File, error) {
	return openIngestOutput(root, rel, scanMaxFileBytes)
}
