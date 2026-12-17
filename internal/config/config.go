package config

import (
	"fmt"
	"net"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/joho/godotenv"
)

type Config struct {
	App       AppConfig
	Server    ServerConfig
	Security  SecurityConfig
	Database  DatabaseConfig
	Signaling SignalingConfig
	Redis     RedisConfig
	NATS      NATSConfig
	TURN      TURNConfig
	CORS      CORSConfig
	RateLimit RateLimitConfig
}

type AppConfig struct {
	Name        string
	Version     string
	Environment string
	LogLevel    string
}

type ServerConfig struct {
	Host            string
	Port            int
	ReadTimeout     time.Duration
	WriteTimeout    time.Duration
	IdleTimeout     time.Duration
	ShutdownTimeout time.Duration
	MaxBodyBytes    int64
}

type SecurityConfig struct {
	JWTSecret       string
	JWTIssuer       string
	AccessTokenTTL  time.Duration
	RefreshTokenTTL time.Duration
	BcryptCost      int
}

type DatabaseConfig struct {
	URL            string
	ConnectTimeout time.Duration
}

type SignalingConfig struct {
	Addr      string
	NodeID    string
	TicketTTL time.Duration
}

type RedisConfig struct {
	URL string
}

type NATSConfig struct {
	URL string
}

type TURNConfig struct {
	Enabled        bool
	URLs           []string
	Secret         string
	Realm          string
	CredentialTTL  time.Duration
	QuotaPerDevice int
}

type CORSConfig struct {
	AllowedOrigins   []string
	AllowedMethods   []string
	AllowedHeaders   []string
	ExposedHeaders   []string
	AllowCredentials bool
	MaxAge           time.Duration
}

type RateLimitConfig struct {
	Enabled           bool
	RequestsPerSecond float64
	Burst             int
}

func Load() (*Config, error) {
	_ = godotenv.Load(".env.local", ".env")

	l := &envLoader{}

	cfg := &Config{
		App: AppConfig{
			Name:        l.String("APP_NAME", "tuth-backend"),
			Version:     l.String("APP_VERSION", "0.1.0"),
			Environment: strings.ToLower(l.String("APP_ENV", "development")),
			LogLevel:    strings.ToLower(l.String("LOG_LEVEL", "info")),
		},
		Server: ServerConfig{
			Host:            l.String("SERVER_HOST", "0.0.0.0"),
			Port:            l.Int("SERVER_PORT", 8080),
			ReadTimeout:     l.Duration("SERVER_READ_TIMEOUT", 15*time.Second),
			WriteTimeout:    l.Duration("SERVER_WRITE_TIMEOUT", 15*time.Second),
			IdleTimeout:     l.Duration("SERVER_IDLE_TIMEOUT", 60*time.Second),
			ShutdownTimeout: l.Duration("SERVER_SHUTDOWN_TIMEOUT", 10*time.Second),
			MaxBodyBytes:    l.Int64("SERVER_MAX_BODY_BYTES", 1<<20),
		},
		Security: SecurityConfig{
			JWTSecret:       l.String("JWT_SECRET", ""),
			JWTIssuer:       l.String("JWT_ISSUER", "tuth"),
			AccessTokenTTL:  l.Duration("JWT_ACCESS_TTL", 15*time.Minute),
			RefreshTokenTTL: l.Duration("JWT_REFRESH_TTL", 7*24*time.Hour),
			BcryptCost:      l.Int("BCRYPT_COST", 12),
		},
		Database: DatabaseConfig{
			URL:            l.String("DATABASE_URL", ""),
			ConnectTimeout: l.Duration("DATABASE_CONNECT_TIMEOUT", 10*time.Second),
		},
		Signaling: SignalingConfig{
			Addr:      l.String("SIGNALING_ADDR", "0.0.0.0:8090"),
			NodeID:    l.String("SIGNALING_NODE_ID", ""),
			TicketTTL: l.Duration("SIGNALING_TICKET_TTL", 2*time.Minute),
		},
		Redis: RedisConfig{
			URL: l.String("REDIS_URL", "redis://localhost:6379/0"),
		},
		NATS: NATSConfig{
			URL: l.String("NATS_URL", "nats://localhost:4222"),
		},
		TURN: TURNConfig{
			Enabled:        l.Bool("TURN_ENABLED", false),
			URLs:           l.CSV("TURN_URLS", nil),
			Secret:         l.String("TURN_SECRET", ""),
			Realm:          l.String("TURN_REALM", "tuth"),
			CredentialTTL:  l.Duration("TURN_TTL", 10*time.Minute),
			QuotaPerDevice: l.Int("TURN_QUOTA_PER_DEVICE", 10),
		},
		CORS: CORSConfig{
			AllowedOrigins:   l.CSV("CORS_ALLOWED_ORIGINS", []string{"http://localhost:3000"}),
			AllowedMethods:   l.CSV("CORS_ALLOWED_METHODS", []string{"GET", "POST", "PUT", "PATCH", "DELETE", "OPTIONS"}),
			AllowedHeaders:   l.CSV("CORS_ALLOWED_HEADERS", []string{"Authorization", "Content-Type", "X-Request-ID"}),
			ExposedHeaders:   l.CSV("CORS_EXPOSED_HEADERS", []string{"X-Request-ID"}),
			AllowCredentials: l.Bool("CORS_ALLOW_CREDENTIALS", true),
			MaxAge:           l.Duration("CORS_MAX_AGE", 12*time.Hour),
		},
		RateLimit: RateLimitConfig{
			Enabled:           l.Bool("RATE_LIMIT_ENABLED", true),
			RequestsPerSecond: l.Float("RATE_LIMIT_RPS", 20),
			Burst:             l.Int("RATE_LIMIT_BURST", 40),
		},
	}

	problems := append(l.problems, cfg.validate()...)
	if len(problems) > 0 {
		return nil, fmt.Errorf("invalid configuration:\n - %s", strings.Join(problems, "\n - "))
	}

	return cfg, nil
}

func (c *Config) Addr() string {
	return net.JoinHostPort(c.Server.Host, strconv.Itoa(c.Server.Port))
}

func (c *Config) IsProduction() bool {
	return c.App.Environment == "production"
}

func (c *Config) validate() []string {
	var problems []string

	switch c.App.Environment {
	case "development", "staging", "production":
	default:
		problems = append(problems, `APP_ENV must be one of "development", "staging", "production"`)
	}

	switch c.App.LogLevel {
	case "debug", "info", "warn", "error":
	default:
		problems = append(problems, `LOG_LEVEL must be one of "debug", "info", "warn", "error"`)
	}

	if c.Server.Port < 1 || c.Server.Port > 65535 {
		problems = append(problems, "SERVER_PORT must be between 1 and 65535")
	}
	if c.Server.ReadTimeout <= 0 || c.Server.WriteTimeout <= 0 || c.Server.IdleTimeout <= 0 || c.Server.ShutdownTimeout <= 0 {
		problems = append(problems, "server timeouts must be positive")
	}
	if c.Server.MaxBodyBytes <= 0 {
		problems = append(problems, "SERVER_MAX_BODY_BYTES must be positive")
	}

	if len(c.Security.JWTSecret) < 32 {
		problems = append(problems, "JWT_SECRET is required and must be at least 32 characters")
	}
	if c.Security.JWTIssuer == "" {
		problems = append(problems, "JWT_ISSUER must not be empty")
	}
	if c.Security.AccessTokenTTL <= 0 || c.Security.RefreshTokenTTL <= 0 {
		problems = append(problems, "token TTLs must be positive")
	}
	if c.Security.RefreshTokenTTL <= c.Security.AccessTokenTTL {
		problems = append(problems, "JWT_REFRESH_TTL must be greater than JWT_ACCESS_TTL")
	}
	if c.Security.BcryptCost < 4 || c.Security.BcryptCost > 31 {
		problems = append(problems, "BCRYPT_COST must be between 4 and 31")
	}

	if c.Database.URL == "" {
		problems = append(problems, "DATABASE_URL is required")
	}
	if c.Database.ConnectTimeout <= 0 {
		problems = append(problems, "DATABASE_CONNECT_TIMEOUT must be positive")
	}

	if c.Signaling.Addr == "" {
		problems = append(problems, "SIGNALING_ADDR must not be empty")
	}
	if c.Signaling.TicketTTL <= 0 {
		problems = append(problems, "SIGNALING_TICKET_TTL must be positive")
	}
	if c.Redis.URL == "" || !validURL(c.Redis.URL, "redis", "rediss", "unix") {
		problems = append(problems, "REDIS_URL must be a valid redis URL")
	}
	if c.NATS.URL == "" || !validURL(c.NATS.URL, "nats", "tls", "ws", "wss") {
		problems = append(problems, "NATS_URL must be a valid nats URL")
	}
	if c.TURN.CredentialTTL <= 0 {
		problems = append(problems, "TURN_TTL must be positive")
	}
	if c.TURN.QuotaPerDevice < 0 {
		problems = append(problems, "TURN_QUOTA_PER_DEVICE must not be negative")
	}
	if c.TURN.Enabled {
		if c.TURN.Secret == "" {
			problems = append(problems, "TURN_SECRET is required when TURN_ENABLED is true")
		}
		if len(c.TURN.URLs) == 0 {
			problems = append(problems, "TURN_URLS must not be empty when TURN_ENABLED is true")
		}
		for _, raw := range c.TURN.URLs {
			if !validURL(raw, "turn", "turns") {
				problems = append(problems, fmt.Sprintf("TURN_URLS contains an invalid url: %s", raw))
			}
		}
		if c.TURN.Realm == "" {
			problems = append(problems, "TURN_REALM must not be empty when TURN_ENABLED is true")
		}
	}

	if len(c.CORS.AllowedOrigins) == 0 {
		problems = append(problems, "CORS_ALLOWED_ORIGINS must not be empty")
	}
	if c.CORS.AllowCredentials {
		for _, origin := range c.CORS.AllowedOrigins {
			if origin == "*" {
				problems = append(problems, `CORS_ALLOWED_ORIGINS cannot contain "*" when CORS_ALLOW_CREDENTIALS is true`)
				break
			}
		}
	}
	if len(c.CORS.AllowedMethods) == 0 {
		problems = append(problems, "CORS_ALLOWED_METHODS must not be empty")
	}
	if len(c.CORS.AllowedHeaders) == 0 {
		problems = append(problems, "CORS_ALLOWED_HEADERS must not be empty")
	}
	if c.CORS.MaxAge < 0 {
		problems = append(problems, "CORS_MAX_AGE must not be negative")
	}

	if c.RateLimit.Enabled {
		if c.RateLimit.RequestsPerSecond <= 0 {
			problems = append(problems, "RATE_LIMIT_RPS must be positive")
		}
		if c.RateLimit.Burst < 1 {
			problems = append(problems, "RATE_LIMIT_BURST must be at least 1")
		}
	}

	return problems
}

func validURL(raw string, schemes ...string) bool {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Scheme == "" {
		return false
	}
	for _, scheme := range schemes {
		if strings.EqualFold(u.Scheme, scheme) {
			return true
		}
	}
	return false
}

type envLoader struct {
	problems []string
}

func (l *envLoader) String(key, fallback string) string {
	v, ok := os.LookupEnv(key)
	if !ok || strings.TrimSpace(v) == "" {
		return fallback
	}
	return strings.TrimSpace(v)
}

func (l *envLoader) Int(key string, fallback int) int {
	raw := l.String(key, "")
	if raw == "" {
		return fallback
	}
	v, err := strconv.Atoi(raw)
	if err != nil {
		l.problems = append(l.problems, fmt.Sprintf("%s must be an integer", key))
		return fallback
	}
	return v
}

func (l *envLoader) Int64(key string, fallback int64) int64 {
	raw := l.String(key, "")
	if raw == "" {
		return fallback
	}
	v, err := strconv.ParseInt(raw, 10, 64)
	if err != nil {
		l.problems = append(l.problems, fmt.Sprintf("%s must be an integer", key))
		return fallback
	}
	return v
}

func (l *envLoader) Float(key string, fallback float64) float64 {
	raw := l.String(key, "")
	if raw == "" {
		return fallback
	}
	v, err := strconv.ParseFloat(raw, 64)
	if err != nil {
		l.problems = append(l.problems, fmt.Sprintf("%s must be a number", key))
		return fallback
	}
	return v
}

func (l *envLoader) Bool(key string, fallback bool) bool {
	raw := l.String(key, "")
	if raw == "" {
		return fallback
	}
	v, err := strconv.ParseBool(raw)
	if err != nil {
		l.problems = append(l.problems, fmt.Sprintf("%s must be a boolean", key))
		return fallback
	}
	return v
}

func (l *envLoader) Duration(key string, fallback time.Duration) time.Duration {
	raw := l.String(key, "")
	if raw == "" {
		return fallback
	}
	v, err := time.ParseDuration(raw)
	if err != nil {
		l.problems = append(l.problems, fmt.Sprintf("%s must be a duration (e.g. 15s, 10m)", key))
		return fallback
	}
	return v
}

func (l *envLoader) CSV(key string, fallback []string) []string {
	raw := l.String(key, "")
	if raw == "" {
		return fallback
	}
	parts := strings.Split(raw, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	if len(out) == 0 {
		return fallback
	}
	return out
}
