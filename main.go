package main

import (
	"context"
	"fmt"
	"log"
	"net/http"

	"github.com/link-vault/internal/cache"
	"github.com/link-vault/internal/config"
	"github.com/link-vault/internal/repository"
)

func main() {
	// ── Configuração ─────────────────────────────────────────
	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("erro na configuração: %v", err)
	}

	ctx := context.Background()

	// ── Banco de dados ────────────────────────────────────────
	pool, err := repository.NewPool(ctx, cfg.DatabaseURL)
	if err != nil {
		log.Fatalf("erro ao conectar no banco: %v", err)
	}
	defer pool.Close()
	log.Println("conexão com PostgreSQL estabelecida")

	// ── Redis ─────────────────────────────────────────────────
	redisClient, err := cache.NewClient(ctx, cfg.RedisURL)
	if err != nil {
		log.Fatalf("erro ao conectar no Redis: %v", err)
	}
	defer redisClient.Close()
	log.Println("conexão com Redis estabelecida")

	// ── Dependências ──────────────────────────────────────────
	_ = repository.NewLinkRepository(pool)
	_ = cache.NewLinkCache(redisClient, cfg.CacheTTLSeconds)

	// ── Rotas ─────────────────────────────────────────────────
	mux := http.NewServeMux()

	mux.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprintln(w, `{"status":"ok"}`)
	})

	// ── Servidor ──────────────────────────────────────────────
	log.Printf("link-vault API listening on :%s", cfg.Port)
	if err := http.ListenAndServe(":"+cfg.Port, mux); err != nil {
		log.Fatalf("server error: %v", err)
	}
}