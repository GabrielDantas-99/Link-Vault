package cache

import (
	"context"
	"fmt"

	"github.com/redis/go-redis/v9"
)

// NewClient cria um cliente Redis a partir de uma URL no formato
// redis://[:password@]host[:port][/db]
// e valida a conexão antes de retornar.
//
// O cliente do go-redis é thread-safe e gerencia um pool interno
// de conexões — pode ser compartilhado entre goroutines.
func NewClient(ctx context.Context, redisURL string) (*redis.Client, error) {
	opts, err := redis.ParseURL(redisURL)
	if err != nil {
		return nil, fmt.Errorf("redis URL inválida: %w", err)
	}

	client := redis.NewClient(opts)

	// Valida que o Redis está acessível
	if err := client.Ping(ctx).Err(); err != nil {
		client.Close()
		return nil, fmt.Errorf("redis inacessível: %w", err)
	}

	return client, nil
}