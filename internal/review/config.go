package review

import (
	"os"
	"path/filepath"
	"strings"
)

// LoadConfig reads .raftgame.toml in dir (if present), then lets environment
// variables win. Everything is optional; an empty Key means review is off.
func LoadConfig(dir string) (Config, error) {
	cfg := Config{}

	path := filepath.Join(dir, ".raftgame.toml")
	data, err := os.ReadFile(path)
	switch {
	case err == nil:
		vals := parseTOML(string(data))
		cfg.Key = vals["api_key"]
		cfg.URL = vals["api_url"]
		cfg.Model = vals["model"]
	case os.IsNotExist(err):
		// Fine: no file, no problem.
	default:
		return Config{}, err
	}

	if v := strings.TrimSpace(os.Getenv("RAFTGAME_API_KEY")); v != "" {
		cfg.Key = v
	}
	if v := strings.TrimSpace(os.Getenv("RAFTGAME_API_URL")); v != "" {
		cfg.URL = v
	}
	if v := strings.TrimSpace(os.Getenv("RAFTGAME_MODEL")); v != "" {
		cfg.Model = v
	}
	return cfg, nil
}

// parseTOML understands the tiny flat subset raftgame documents: top-level
// `key = "value"` pairs, comments, and blank lines. Sections are ignored.
func parseTOML(src string) map[string]string {
	out := map[string]string{}
	for _, raw := range strings.Split(src, "\n") {
		line := strings.TrimSpace(raw)
		if line == "" || strings.HasPrefix(line, "#") || strings.HasPrefix(line, "[") {
			continue
		}
		eq := strings.IndexByte(line, '=')
		if eq < 0 {
			continue
		}
		key := strings.TrimSpace(line[:eq])
		if key == "" {
			continue
		}
		out[key] = parseValue(line[eq+1:])
	}
	return out
}

func parseValue(v string) string {
	v = strings.TrimSpace(v)
	if strings.HasPrefix(v, `"`) {
		var b strings.Builder
		for i := 1; i < len(v); i++ {
			switch {
			case v[i] == '\\' && i+1 < len(v):
				i++
				b.WriteByte(v[i])
			case v[i] == '"':
				return b.String()
			default:
				b.WriteByte(v[i])
			}
		}
		return b.String()
	}
	if i := strings.IndexByte(v, '#'); i >= 0 {
		v = v[:i]
	}
	return strings.TrimSpace(v)
}
