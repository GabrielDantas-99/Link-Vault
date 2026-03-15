package config

import (
	"fmt"
	"os"
	"strconv"
)

// Config centraliza todas as configurações lidas do ambiente.
// Valores padrão são aplicados quando a variável não está definida.
type Config struct {
	// Servidor
	Port string

	DatabaseURL string

	RedisURL string

	// Comportamento da aplicação
	BaseURL         string
	SlugLength      int
	CacheTTLSeconds int
}

// Load lê as variáveis de ambiente e retorna um Config preenchido.
// Retorna erro se alguma variável obrigatória estiver ausente.
func Load() (*Config, error) {
	dbURL := os.Getenv("DATABASE_URL")
	if dbURL == "" {
		return nil, fmt.Errorf("variável DATABASE_URL não definida")
	}

	redisURL := os.Getenv("REDIS_URL")
	if redisURL == "" {
		return nil, fmt.Errorf("variável REDIS_URL não definida")
	}

	cfg := &Config{
		Port:        getEnv("PORT", "8080"),
		DatabaseURL: dbURL,
		RedisURL:    redisURL,
		BaseURL:     getEnv("BASE_URL", "http://localhost"),
	}

	var err error

	cfg.SlugLength, err = getEnvInt("SLUG_LENGTH", 6)
	if err != nil {
		return nil, fmt.Errorf("SLUG_LENGTH inválido: %w", err)
	}

	cfg.CacheTTLSeconds, err = getEnvInt("CACHE_TTL_SECONDS", 3600)
	if err != nil {
		return nil, fmt.Errorf("CACHE_TTL_SECONDS inválido: %w", err)
	}

	return cfg, nil
}

// getEnv retorna o valor da variável ou o fallback se ela estiver vazia.
func getEnv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

// getEnvInt retorna o valor inteiro da variável ou o fallback.
func getEnvInt(key string, fallback int) (int, error) {
	v := os.Getenv(key)
	if v == "" {
		return fallback, nil
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return 0, err
	}
	return n, nil
}