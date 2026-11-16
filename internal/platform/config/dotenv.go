package config

import (
	"fmt"
	"os"
	"strings"
)

// envFileName is the optional dotenv file read at startup. It is resolved
// relative to the working directory, which for `go run ./cmd/server` is the
// repository root.
const envFileName = ".env"

// loadDotEnv reads .env, if there is one, and exports the variables it names.
//
// Real environment variables always win: a value already present in the process
// environment is never overwritten. That ordering matters because a deployment
// sets its configuration through the process environment and a leftover .env in
// the checkout must not quietly beat it.
//
// The file is deliberately tiny — `KEY=VALUE` per line, `#` comments, optional
// single or double quotes around the value, no interpolation, no `export`. A
// configuration file that needs a parser is a configuration file that will
// surprise someone; this one is meant to be read at a glance.
func loadDotEnv() []error {
	path := strings.TrimSpace(os.Getenv("ENV_FILE"))
	if path == "" {
		path = envFileName
	}

	raw, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			// Not having one is the normal case, not a problem.
			return nil
		}
		return []error{fmt.Errorf("read %s: %w", path, err)}
	}

	var errs []error
	for index, line := range strings.Split(string(raw), "\n") {
		line = strings.TrimSpace(strings.TrimSuffix(line, "\r"))
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}

		key, value, found := strings.Cut(line, "=")
		key = strings.TrimSpace(strings.TrimPrefix(key, "export "))
		if !found || key == "" {
			// A line the loader cannot understand is reported with its number:
			// silently ignoring it is how "I set the key" turns into an hour of
			// debugging a feature that was never switched on.
			errs = append(errs, fmt.Errorf("%s:%d: expected KEY=VALUE", path, index+1))
			continue
		}
		if _, exists := os.LookupEnv(key); exists {
			continue
		}

		value = strings.TrimSpace(value)
		if len(value) >= 2 {
			if (value[0] == '"' && value[len(value)-1] == '"') ||
				(value[0] == '\'' && value[len(value)-1] == '\'') {
				value = value[1 : len(value)-1]
			}
		}
		if err := os.Setenv(key, value); err != nil {
			errs = append(errs, fmt.Errorf("%s:%d: %w", path, index+1, err))
		}
	}
	return errs
}
