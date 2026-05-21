package config

import (
	"bufio"
	"errors"
	"fmt"
	"net/url"
	"os"
	"sort"
	"strconv"
	"strings"
	"time"
)

const (
	DefaultConfigPath        = "configs/gateway.yaml"
	defaultPort              = 8080
	defaultRequestsPerMinute = 60
	defaultRouteTimeout      = 3 * time.Second
)

type Config struct {
	Server    ServerConfig    `json:"server"`
	Auth      AuthConfig      `json:"auth"`
	RateLimit RateLimitConfig `json:"rate_limit"`
	Health    HealthConfig    `json:"health"`
	Routes    []RouteConfig   `json:"routes"`
}

type ServerConfig struct {
	Port int `json:"port"`
}

type AuthConfig struct {
	Enabled   bool   `json:"enabled"`
	JWTSecret string `json:"-"`
}

type RateLimitConfig struct {
	Enabled           bool `json:"enabled"`
	RequestsPerMinute int  `json:"requests_per_minute"`
}

type HealthConfig struct {
	IntervalSeconds  int `json:"interval_seconds"`
	FailureThreshold int `json:"failure_threshold"`
	TimeoutMs        int `json:"timeout_ms"`
}

type RouteConfig struct {
	Name         string `json:"name"`
	PathPrefix   string `json:"path_prefix"`
	Target       string `json:"target"`
	TimeoutMs    int    `json:"timeout_ms"`
	AuthRequired bool   `json:"auth_required"`
}

func Load(path string) (*Config, error) {
	if strings.TrimSpace(path) == "" {
		path = DefaultConfigPath
	}

	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read config %q: %w", path, err)
	}

	cfg, err := parseYAML(data)
	if err != nil {
		return nil, fmt.Errorf("parse config %q: %w", path, err)
	}

	if err := cfg.Validate(); err != nil {
		return nil, err
	}

	return cfg, nil
}

func (c *Config) Validate() error {
	if c.Server.Port == 0 {
		c.Server.Port = defaultPort
	}
	if c.Server.Port < 1 || c.Server.Port > 65535 {
		return fmt.Errorf("server.port must be between 1 and 65535")
	}

	if c.Auth.Enabled && strings.TrimSpace(c.Auth.JWTSecret) == "" {
		return errors.New("auth.jwt_secret is required when auth.enabled is true")
	}

	if c.RateLimit.Enabled && c.RateLimit.RequestsPerMinute <= 0 {
		c.RateLimit.RequestsPerMinute = defaultRequestsPerMinute
	}

	if c.Health.IntervalSeconds <= 0 {
		c.Health.IntervalSeconds = 10
	}
	if c.Health.FailureThreshold <= 0 {
		c.Health.FailureThreshold = 2
	}
	if c.Health.TimeoutMs <= 0 {
		c.Health.TimeoutMs = 1000
	}

	if len(c.Routes) == 0 {
		return errors.New("at least one route is required")
	}

	seenNames := make(map[string]struct{}, len(c.Routes))
	seenPrefixes := make(map[string]struct{}, len(c.Routes))
	for i := range c.Routes {
		route := &c.Routes[i]
		route.Name = strings.TrimSpace(route.Name)
		route.PathPrefix = strings.TrimSpace(route.PathPrefix)
		route.Target = strings.TrimSpace(route.Target)

		if route.Name == "" {
			return fmt.Errorf("routes[%d].name is required", i)
		}
		if _, ok := seenNames[route.Name]; ok {
			return fmt.Errorf("duplicate route name %q", route.Name)
		}
		seenNames[route.Name] = struct{}{}

		if route.PathPrefix == "" || !strings.HasPrefix(route.PathPrefix, "/") {
			return fmt.Errorf("routes[%d].path_prefix must start with /", i)
		}
		if len(route.PathPrefix) > 1 {
			route.PathPrefix = strings.TrimRight(route.PathPrefix, "/")
		}
		if _, ok := seenPrefixes[route.PathPrefix]; ok {
			return fmt.Errorf("duplicate route path_prefix %q", route.PathPrefix)
		}
		seenPrefixes[route.PathPrefix] = struct{}{}

		target, err := url.Parse(route.Target)
		if err != nil || target.Scheme == "" || target.Host == "" {
			return fmt.Errorf("routes[%d].target must be an absolute URL", i)
		}
		if target.Scheme != "http" && target.Scheme != "https" {
			return fmt.Errorf("routes[%d].target must use http or https", i)
		}

		if route.TimeoutMs <= 0 {
			route.TimeoutMs = int(defaultRouteTimeout / time.Millisecond)
		}
	}

	sort.SliceStable(c.Routes, func(i, j int) bool {
		return len(c.Routes[i].PathPrefix) > len(c.Routes[j].PathPrefix)
	})

	return nil
}

func (r RouteConfig) Timeout() time.Duration {
	if r.TimeoutMs <= 0 {
		return defaultRouteTimeout
	}
	return time.Duration(r.TimeoutMs) * time.Millisecond
}

func (c Config) Address() string {
	return fmt.Sprintf(":%d", c.Server.Port)
}

func parseYAML(data []byte) (*Config, error) {
	var cfg Config
	var section string
	currentRoute := -1

	scanner := bufio.NewScanner(strings.NewReader(string(data)))
	for lineNo := 1; scanner.Scan(); lineNo++ {
		raw := stripComment(scanner.Text())
		if strings.TrimSpace(raw) == "" {
			continue
		}

		indent := leadingSpaces(raw)
		line := strings.TrimSpace(raw)

		switch {
		case indent == 0 && strings.HasSuffix(line, ":"):
			section = strings.TrimSuffix(line, ":")
			currentRoute = -1
			if !knownSection(section) {
				return nil, fmt.Errorf("line %d: unknown section %q", lineNo, section)
			}
		case section == "routes" && strings.HasPrefix(line, "- "):
			cfg.Routes = append(cfg.Routes, RouteConfig{})
			currentRoute = len(cfg.Routes) - 1
			entry := strings.TrimSpace(strings.TrimPrefix(line, "- "))
			if entry == "" {
				continue
			}
			key, value, err := splitKeyValue(entry, lineNo)
			if err != nil {
				return nil, err
			}
			if err := applyRoute(&cfg.Routes[currentRoute], key, value, lineNo); err != nil {
				return nil, err
			}
		case section == "routes":
			if currentRoute < 0 {
				return nil, fmt.Errorf("line %d: route field found before route item", lineNo)
			}
			key, value, err := splitKeyValue(line, lineNo)
			if err != nil {
				return nil, err
			}
			if err := applyRoute(&cfg.Routes[currentRoute], key, value, lineNo); err != nil {
				return nil, err
			}
		default:
			key, value, err := splitKeyValue(line, lineNo)
			if err != nil {
				return nil, err
			}
			if err := applyScalar(&cfg, section, key, value, lineNo); err != nil {
				return nil, err
			}
		}
	}
	if err := scanner.Err(); err != nil {
		return nil, err
	}

	return &cfg, nil
}

func knownSection(section string) bool {
	switch section {
	case "server", "auth", "rate_limit", "health", "routes":
		return true
	default:
		return false
	}
}

func applyScalar(cfg *Config, section, key, value string, lineNo int) error {
	switch section {
	case "server":
		if key != "port" {
			return unknownKey(section, key, lineNo)
		}
		port, err := parseInt(value, lineNo)
		if err != nil {
			return err
		}
		cfg.Server.Port = port
	case "auth":
		switch key {
		case "enabled":
			enabled, err := parseBool(value, lineNo)
			if err != nil {
				return err
			}
			cfg.Auth.Enabled = enabled
		case "jwt_secret":
			cfg.Auth.JWTSecret = parseString(value)
		default:
			return unknownKey(section, key, lineNo)
		}
	case "rate_limit":
		switch key {
		case "enabled":
			enabled, err := parseBool(value, lineNo)
			if err != nil {
				return err
			}
			cfg.RateLimit.Enabled = enabled
		case "requests_per_minute":
			limit, err := parseInt(value, lineNo)
			if err != nil {
				return err
			}
			cfg.RateLimit.RequestsPerMinute = limit
		default:
			return unknownKey(section, key, lineNo)
		}
	case "health":
		number, err := parseInt(value, lineNo)
		if err != nil {
			return err
		}
		switch key {
		case "interval_seconds":
			cfg.Health.IntervalSeconds = number
		case "failure_threshold":
			cfg.Health.FailureThreshold = number
		case "timeout_ms":
			cfg.Health.TimeoutMs = number
		default:
			return unknownKey(section, key, lineNo)
		}
	default:
		return fmt.Errorf("line %d: field %q is not inside a known section", lineNo, key)
	}
	return nil
}

func applyRoute(route *RouteConfig, key, value string, lineNo int) error {
	switch key {
	case "name":
		route.Name = parseString(value)
	case "path_prefix":
		route.PathPrefix = parseString(value)
	case "target":
		route.Target = parseString(value)
	case "timeout_ms":
		timeout, err := parseInt(value, lineNo)
		if err != nil {
			return err
		}
		route.TimeoutMs = timeout
	case "auth_required":
		required, err := parseBool(value, lineNo)
		if err != nil {
			return err
		}
		route.AuthRequired = required
	default:
		return unknownKey("routes", key, lineNo)
	}
	return nil
}

func splitKeyValue(line string, lineNo int) (string, string, error) {
	before, after, ok := strings.Cut(line, ":")
	if !ok {
		return "", "", fmt.Errorf("line %d: expected key: value", lineNo)
	}
	key := strings.TrimSpace(before)
	if key == "" {
		return "", "", fmt.Errorf("line %d: empty key", lineNo)
	}
	return key, strings.TrimSpace(after), nil
}

func parseString(value string) string {
	value = strings.TrimSpace(value)
	if len(value) >= 2 {
		if (value[0] == '"' && value[len(value)-1] == '"') || (value[0] == '\'' && value[len(value)-1] == '\'') {
			return value[1 : len(value)-1]
		}
	}
	return value
}

func parseInt(value string, lineNo int) (int, error) {
	number, err := strconv.Atoi(parseString(value))
	if err != nil {
		return 0, fmt.Errorf("line %d: expected integer, got %q", lineNo, value)
	}
	return number, nil
}

func parseBool(value string, lineNo int) (bool, error) {
	switch strings.ToLower(parseString(value)) {
	case "true":
		return true, nil
	case "false":
		return false, nil
	default:
		return false, fmt.Errorf("line %d: expected boolean, got %q", lineNo, value)
	}
}

func stripComment(line string) string {
	inSingle := false
	inDouble := false
	for i, r := range line {
		switch r {
		case '\'':
			if !inDouble {
				inSingle = !inSingle
			}
		case '"':
			if !inSingle {
				inDouble = !inDouble
			}
		case '#':
			if !inSingle && !inDouble {
				return line[:i]
			}
		}
	}
	return line
}

func leadingSpaces(line string) int {
	return len(line) - len(strings.TrimLeft(line, " "))
}

func unknownKey(section, key string, lineNo int) error {
	return fmt.Errorf("line %d: unknown key %q in %s", lineNo, key, section)
}
