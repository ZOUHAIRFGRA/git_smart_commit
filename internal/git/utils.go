package git

import (
	"os"
)

// openFile opens a file for reading
func openFile(path string) (*os.File, error) {
	return os.Open(path)
}

// fileExists checks if a file exists
func fileExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

// ShouldIgnore checks if a path should be ignored based on patterns
func ShouldIgnore(path string, patterns []string) bool {
	for _, pattern := range patterns {
		if matchGlob(pattern, path) {
			return true
		}
	}
	return false
}

// matchGlob performs simple glob matching
func matchGlob(pattern, path string) bool {
	// Simple implementation - can be extended with filepath.Match
	if pattern == "" {
		return false
	}

	// Handle directory patterns ending with /
	if pattern[len(pattern)-1] == '/' {
		pattern = pattern[:len(pattern)-1]
		// Check if path starts with pattern (directory match)
		if len(path) >= len(pattern) && path[:len(pattern)] == pattern {
			if len(path) == len(pattern) || path[len(pattern)] == '/' {
				return true
			}
		}
		return false
	}

	// Handle extension patterns like *.lock
	if pattern[0] == '*' && pattern[1] == '.' {
		ext := pattern[1:]
		if len(path) >= len(ext) && path[len(path)-len(ext):] == ext {
			return true
		}
		return false
	}

	// Exact match
	return pattern == path
}
