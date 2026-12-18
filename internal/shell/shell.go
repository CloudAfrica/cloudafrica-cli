// Package shell has what running other programs needs.
package shell

import "strings"

// Quote quotes path for a POSIX shell when it needs it.
func Quote(path string) string {
	if strings.Trim(path, "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789/._-+") == "" {
		return path
	}
	return "'" + strings.ReplaceAll(path, "'", `'\''`) + "'"
}

// WithoutCredentials is env without the CLOUDAFRICA_* variables, for a child that is not ca doing the
// person's request.
func WithoutCredentials(env []string) []string {
	kept := make([]string, 0, len(env))
	for _, kv := range env {
		if !strings.HasPrefix(strings.ToUpper(kv), "CLOUDAFRICA_") {
			kept = append(kept, kv)
		}
	}
	return kept
}
