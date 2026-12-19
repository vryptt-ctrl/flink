package config

import (
	"bufio"
	"os"
	"strconv"
	"strings"
)

type Config struct {
	Addr         string
	DBPath       string
	CookieSecure bool

	MaxUploadBytes     int64
	AuditRetentionDays int

	R2AccountID       string
	R2Endpoint        string
	R2AccessKeyID     string
	R2SecretAccessKey string
	R2Bucket          string
	RootPrefix        string
}

func Load() Config {
	loadDotEnv(".env")
	return Config{
		Addr:               env("ADDR", ":8080"),
		DBPath:             env("DB_PATH", "./data/flink.db"),
		CookieSecure:       envBool("COOKIE_SECURE", false),
		MaxUploadBytes:     int64(envInt("MAX_UPLOAD_MB", 0)) << 20,
		AuditRetentionDays: envInt("AUDIT_RETENTION_DAYS", 90),
		R2AccountID:        env("R2_ACCOUNT_ID", ""),
		R2Endpoint:         env("R2_ENDPOINT", ""),
		R2AccessKeyID:      env("R2_ACCESS_KEY_ID", ""),
		R2SecretAccessKey:  env("R2_SECRET_ACCESS_KEY", ""),
		R2Bucket:           env("R2_BUCKET", ""),
		RootPrefix:         strings.Trim(env("ROOT_PREFIX", ""), "/"),
	}
}

func env(key, fallback string) string {
	if v, ok := os.LookupEnv(key); ok && v != "" {
		return v
	}
	return fallback
}

func (c Config) S3Endpoint() string {
	if c.R2Endpoint != "" {
		return strings.TrimSuffix(c.R2Endpoint, "/")
	}
	if c.R2AccountID != "" {
		return "https://" + c.R2AccountID + ".r2.cloudflarestorage.com"
	}
	return ""
}

func envBool(key string, fallback bool) bool {
	v, ok := os.LookupEnv(key)
	if !ok || v == "" {
		return fallback
	}
	b, err := strconv.ParseBool(v)
	if err != nil {
		return fallback
	}
	return b
}

func envInt(key string, fallback int) int {
	v, ok := os.LookupEnv(key)
	if !ok || v == "" {
		return fallback
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return fallback
	}
	return n
}

func loadDotEnv(path string) {
	f, err := os.Open(path)
	if err != nil {
		return
	}
	defer f.Close()

	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		key, value, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		key = strings.TrimSpace(key)
		value = strings.Trim(strings.TrimSpace(value), `"'`)
		if _, exists := os.LookupEnv(key); !exists {
			_ = os.Setenv(key, value)
		}
	}
}
