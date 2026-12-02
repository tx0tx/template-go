package gittest

import (
	"fmt"
	"os"
)

// Identity is the author and committer every hermetic test binary uses.
const (
	Name  = "Test User"
	Email = "test@example.com"
)

// Isolate points git at a fixed identity and ignores the global and system
// configuration, so a test passes the same on a machine with no git setup.
// Call it from TestMain: t.Setenv cannot be used by parallel tests.
func Isolate() error {
	env := map[string]string{
		"GIT_AUTHOR_NAME":     Name,
		"GIT_AUTHOR_EMAIL":    Email,
		"GIT_COMMITTER_NAME":  Name,
		"GIT_COMMITTER_EMAIL": Email,
		"GIT_CONFIG_GLOBAL":   os.DevNull,
		"GIT_CONFIG_NOSYSTEM": "1",
	}

	for key, value := range env {
		if err := os.Setenv(key, value); err != nil {
			return fmt.Errorf("set %s: %w", key, err)
		}
	}

	return nil
}
