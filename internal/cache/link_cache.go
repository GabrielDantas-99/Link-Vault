package cache

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/redis/go-redis/v9"
)

// ErrCacheMiss é retornado quando o slug não está no cache.
// O handler deve tratar esse erro buscando no banco de dados.
var ErrCacheMiss = errors.New("cache miss")

// LinkCache encapsula as operações de cache relacionadas a links.
// Armazena apenas a URL original (string) — o dado mais simples
// e mais consultado durante o redirecionamento.
type LinkCache struct {
	client *redis.Client
	ttl    time.Duration
}

// NewLinkCache cria um cache com o TTL configurado via variável de ambiente.
func NewLinkCache(client *redis.Client, ttlSeconds int) *LinkCache {
	return &LinkCache{
		client: client,
		ttl:    time.Duration(ttlSeconds) * time.Second,
	}
}

// keyFor gera a chave Redis para um slug.
// O prefixo "link:" evita colisões com outras chaves no mesmo Redis.
//
// Exemplo: keyFor("abc123") → "link:abc123"
func keyFor(slug string) string {
	return "link:" + slug
}

// Set armazena a URL original de um slug no Redis com TTL.
// Se a chave já existir, ela é sobrescrita e o TTL é reiniciado.
func (c *LinkCache) Set(ctx context.Context, slug, originalURL string) error {
	err := c.client.Set(ctx, keyFor(slug), originalURL, c.ttl).Err()
	if err != nil {
		return fmt.Errorf("cache set [%s]: %w", slug, err)
	}
	return nil
}

// Get retorna a URL original armazenada para o slug.
// Retorna ErrCacheMiss se a chave não existir ou tiver expirado.
func (c *LinkCache) Get(ctx context.Context, slug string) (string, error) {
	val, err := c.client.Get(ctx, keyFor(slug)).Result()
	if err != nil {
		// redis.Nil é o erro retornado quando a chave não existe
		if errors.Is(err, redis.Nil) {
			return "", ErrCacheMiss
		}
		return "", fmt.Errorf("cache get [%s]: %w", slug, err)
	}
	return val, nil
}

// Delete remove a entrada de cache para o slug.
// Chamado quando um link é deletado para evitar cache stale.
// Não retorna erro se a chave não existir — é idempotente.
func (c *LinkCache) Delete(ctx context.Context, slug string) error {
	err := c.client.Del(ctx, keyFor(slug)).Err()
	if err != nil {
		return fmt.Errorf("cache delete [%s]: %w", slug, err)
	}
	return nil
}