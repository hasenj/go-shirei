package urilist

import (
	"net/url"
	"strings"
)

// Parse extracts local POSIX file paths from an RFC 2483 text/uri-list payload.
// Comments (#), blank lines, non-file schemes, remote hosts, NUL bytes, and
// malformed URIs are skipped; input order is preserved.
func Parse(raw string) []string {
	raw = strings.TrimRight(raw, "\x00")
	if raw == "" {
		return nil
	}
	var out []string
	for line := range strings.SplitSeq(raw, "\n") {
		line = strings.TrimSuffix(line, "\r")
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		u, err := url.Parse(line)
		if err != nil {
			continue
		}
		if !strings.EqualFold(u.Scheme, "file") {
			continue
		}
		if u.Host != "" && !strings.EqualFold(u.Host, "localhost") {
			continue
		}
		path := u.Path
		if path == "" || !strings.HasPrefix(path, "/") || strings.ContainsRune(path, 0) {
			continue
		}
		out = append(out, path)
	}
	return out
}
