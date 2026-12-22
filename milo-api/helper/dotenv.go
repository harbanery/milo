package helper

import (
	"bufio"
	"os"
	"strings"
)

// LoadDotEnv reads a .env file (default "./.env") into the process
// environment so local development works with plain `go run .` / `air`
// (viper's AutomaticEnv only reads OS environment variables).
//
// Rules:
//   - Missing file → silent no-op (production/Docker passes real env vars).
//   - Existing environment variables always win (never overwritten).
//   - Lines starting with "#" and blank lines are skipped.
//   - Optional single/double quotes around the value are stripped.
//   - "export KEY=VALUE" syntax is supported.
//
// Returns the first error encountered while reading, if any.
func LoadDotEnv(paths ...string) error {
	path := ".env"
	if len(paths) > 0 && paths[0] != "" {
		path = paths[0]
	}

	file, err := os.Open(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	defer func() {
		_ = file.Close()
	}()

	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		line = strings.TrimPrefix(line, "export ")

		key, value, found := strings.Cut(line, "=")
		if !found {
			continue
		}
		key = strings.TrimSpace(key)
		if key == "" {
			continue
		}
		value = strings.TrimSpace(value)
		if len(value) >= 2 {
			if (value[0] == '"' && value[len(value)-1] == '"') ||
				(value[0] == '\'' && value[len(value)-1] == '\'') {
				value = value[1 : len(value)-1]
			}
		}
		if _, exists := os.LookupEnv(key); exists {
			continue
		}
		if err := os.Setenv(key, value); err != nil {
			return err
		}
	}

	return scanner.Err()
}
