package config

import (
	"os"
	"strconv"
	"strings"
	"time"
)

const (
	DefaultPort           = "8000"
	DefaultDataset        = "marts"
	DefaultMetaTTLSeconds = 300
	DefaultMaxBytesBilled = int64(1 << 30) // 1 GiB
	DefaultPublicBaseURL  = "https://weather.jeysel.dev"
)

// Config centraliza as variáveis de ambiente da Serving API.
type Config struct {
	Port            string
	GCPProject      string
	BQDataset       string
	BQSeedsDataset  string
	BQLocation      string
	BQEndpoint      string
	CredentialsPath string
	MetaTTL         time.Duration
	MaxBytesBilled  int64
	StaticDir       string
	PublicBaseURL   string
}

// FromEnv carrega a configuração do ambiente com os mesmos defaults da API anterior.
func FromEnv() Config {
	dataset := envOr("BIGQUERY_DATASET", DefaultDataset)
	seedsDataset := envOr("BIGQUERY_SEEDS_DATASET", dataset)
	ttlSecs := envIntOr("BIGQUERY_META_TTL_SECONDS", DefaultMetaTTLSeconds)
	if ttlSecs < 0 {
		ttlSecs = 0
	}
	maxBytes := envInt64Or("BIGQUERY_MAX_BYTES_BILLED", DefaultMaxBytesBilled)
	if maxBytes <= 0 {
		maxBytes = DefaultMaxBytesBilled
	}
	baseURL := strings.TrimRight(envOr("PUBLIC_BASE_URL", DefaultPublicBaseURL), "/")

	return Config{
		Port:            envOr("PORT", DefaultPort),
		GCPProject:      os.Getenv("GCP_PROJECT_ID"),
		BQDataset:       dataset,
		BQSeedsDataset:  seedsDataset,
		BQLocation:      os.Getenv("BIGQUERY_LOCATION"),
		BQEndpoint:      os.Getenv("BIGQUERY_API_ENDPOINT"),
		CredentialsPath: os.Getenv("GOOGLE_APPLICATION_CREDENTIALS_API"),
		MetaTTL:         time.Duration(ttlSecs) * time.Second,
		MaxBytesBilled:  maxBytes,
		StaticDir:       os.Getenv("STATIC_DIR"),
		PublicBaseURL:   baseURL,
	}
}

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func envIntOr(key string, fallback int) int {
	v := os.Getenv(key)
	if v == "" {
		return fallback
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return fallback
	}
	return n
}

func envInt64Or(key string, fallback int64) int64 {
	v := os.Getenv(key)
	if v == "" {
		return fallback
	}
	n, err := strconv.ParseInt(v, 10, 64)
	if err != nil {
		return fallback
	}
	return n
}
