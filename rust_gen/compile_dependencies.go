package rust_gen

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"guify_my_script/logger"
)

type RustAptDependencies struct {
	AMD64   []string `json:"amd64"`
	AArch64 []string `json:"aarch64"`
}

var aptPackageName = regexp.MustCompile(`^[a-z0-9][a-z0-9+.-]*(?::[a-z0-9]+)?(?:=[a-zA-Z0-9.+:~_-]+)?$`)

func RustCompileDependenciesFromTable(raw string) (RustAptDependencies, error) {
	deps := RustAptDependencies{AMD64: []string{}, AArch64: []string{}}
	if strings.TrimSpace(raw) == "" || strings.TrimSpace(raw) == "[]" {
		return deps, nil
	}
	var payload any
	if err := json.Unmarshal([]byte(raw), &payload); err != nil {
		return deps, fmt.Errorf("compile dependency table is invalid JSON: %w", err)
	}
	if obj, ok := payload.(map[string]any); ok {
		if rows, exists := obj["rows"]; exists {
			payload = rows
		}
	}
	rows, ok := payload.([]any)
	if !ok {
		return deps, fmt.Errorf("compile dependency table must be a JSON array")
	}
	seen := map[string]bool{}
	for i, rawRow := range rows {
		var amd, arm any
		switch row := rawRow.(type) {
		case []any:
			if len(row) > 0 {
				amd = row[0]
			}
			if len(row) > 1 {
				arm = row[1]
			}
			if len(row) > 2 {
				return deps, fmt.Errorf("dependency row %d has more than two cells", i+1)
			}
		case map[string]any:
			amd, arm = row["amd64"], row["aarch64"]
		default:
			return deps, fmt.Errorf("dependency row %d must be an array or object", i+1)
		}
		for _, entry := range []struct {
			arch  string
			value any
		}{{"amd64", amd}, {"aarch64", arm}} {
			if entry.value == nil {
				continue
			}
			name, ok := entry.value.(string)
			if !ok {
				return deps, fmt.Errorf("dependency row %d %s value must be a string", i+1, entry.arch)
			}
			name = strings.TrimSpace(name)
			if name == "" {
				continue
			}
			if !aptPackageName.MatchString(name) {
				return deps, fmt.Errorf("dependency %q is not a valid Debian package spec", name)
			}
			key := entry.arch + ":" + name
			if seen[key] {
				continue
			}
			seen[key] = true
			if entry.arch == "amd64" {
				deps.AMD64 = append(deps.AMD64, name)
			} else {
				deps.AArch64 = append(deps.AArch64, name)
			}
		}
	}
	return deps, nil
}

// MergeRustCompileDependencies updates only compile.dependencies.apt and retains
// the rest of an existing config, including unrelated compile keys.
func MergeRustCompileDependencies(configPath, tableJSON string) error {
	if strings.TrimSpace(configPath) == "" {
		configPath = "config.json"
	}
	deps, err := RustCompileDependenciesFromTable(tableJSON)
	if err != nil {
		return err
	}
	var root map[string]any
	data, err := os.ReadFile(configPath)
	if err != nil {
		return fmt.Errorf("read generated config %q: %w", configPath, err)
	}
	if err := json.Unmarshal(data, &root); err != nil {
		return fmt.Errorf("parse generated config %q: %w", configPath, err)
	}
	if root == nil {
		return fmt.Errorf("generated config %q must contain a top-level JSON object", configPath)
	}
	compile := map[string]any{}
	if existing, exists := root["compile"]; exists {
		var ok bool
		compile, ok = existing.(map[string]any)
		if !ok {
			return fmt.Errorf("existing compile section must be a JSON object")
		}
	}
	depSection := map[string]any{}
	if existing, exists := compile["dependencies"]; exists {
		var ok bool
		depSection, ok = existing.(map[string]any)
		if !ok {
			return fmt.Errorf("existing compile.dependencies section must be a JSON object")
		}
	}
	depSection["apt"] = map[string]any{"amd64": deps.AMD64, "aarch64": deps.AArch64}
	compile["dependencies"] = depSection
	root["compile"] = compile
	encoded, err := json.MarshalIndent(root, "", "  ")
	if err != nil {
		return fmt.Errorf("encode merged compile config: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(configPath), 0755); err != nil {
		return err
	}
	tmp := configPath + ".tmp"
	if err := os.WriteFile(tmp, append(encoded, '\n'), 0644); err != nil {
		return err
	}
	if err := os.Rename(tmp, configPath); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}

// GetRustCompileDependenciesTableJSON renders stored architecture lists as a
// two-column row array for TABLE endpoints.
func GetRustCompileDependenciesTableJSON(configPath, logLevel string) (string, error) {
	lvl := logger.ParseLogLevel(logLevel)
	logJSON := func(value string) (string, error) {
		logger.Data(lvl, "%s", value)
		return value, nil
	}
	if strings.TrimSpace(configPath) == "" {
		return logJSON("[]")
	}
	data, err := os.ReadFile(configPath)
	if err != nil {
		if os.IsNotExist(err) {
			return logJSON("[]")
		}
		return "", err
	}
	var root struct {
		Compile struct {
			Dependencies struct {
				Apt RustAptDependencies `json:"apt"`
			} `json:"dependencies"`
		} `json:"compile"`
	}
	if err := json.Unmarshal(data, &root); err != nil {
		return "", err
	}
	count := len(root.Compile.Dependencies.Apt.AMD64)
	if len(root.Compile.Dependencies.Apt.AArch64) > count {
		count = len(root.Compile.Dependencies.Apt.AArch64)
	}
	rows := make([][]any, count)
	for i := 0; i < count; i++ {
		var amd, arm any
		if i < len(root.Compile.Dependencies.Apt.AMD64) {
			amd = root.Compile.Dependencies.Apt.AMD64[i]
		}
		if i < len(root.Compile.Dependencies.Apt.AArch64) {
			arm = root.Compile.Dependencies.Apt.AArch64[i]
		}
		rows[i] = []any{amd, arm}
	}
	encoded, err := json.Marshal(rows)
	if err != nil {
		return "", err
	}
	return logJSON(string(encoded))
}
