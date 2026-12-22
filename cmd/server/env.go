package main

import (
	"bufio"
	"os"
	"strings"
)

// loadDotEnv loads KEY=VALUE pairs from a local .env file without overwriting
// environment variables that are already set in the process environment.
func loadDotEnv(path string) error {
	file, err := os.Open(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	defer file.Close()

	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if strings.HasPrefix(line, "export ") {
			line = strings.TrimSpace(strings.TrimPrefix(line, "export "))
		}
		eq := strings.IndexByte(line, '=')
		if eq <= 0 {
			continue
		}
		key := strings.TrimSpace(line[:eq])
		if key == "" {
			continue
		}
		if _, exists := os.LookupEnv(key); exists {
			continue
		}
		val := parseDotEnvValue(line[eq+1:])
		_ = os.Setenv(key, val)
	}
	return scanner.Err()
}

func parseDotEnvValue(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if len(trimmed) >= 2 {
		if trimmed[0] == '\'' && trimmed[len(trimmed)-1] == '\'' {
			return trimmed[1 : len(trimmed)-1]
		}
		if trimmed[0] == '"' && trimmed[len(trimmed)-1] == '"' {
			inner := trimmed[1 : len(trimmed)-1]
			replacer := strings.NewReplacer(
				`\"`, `"`,
				`\\`, `\`,
				`\n`, "\n",
				`\r`, "\r",
				`\t`, "\t",
			)
			return replacer.Replace(inner)
		}
	}
	// Preserve unquoted values verbatim (including '#' characters in passwords).
	return trimmed
}
