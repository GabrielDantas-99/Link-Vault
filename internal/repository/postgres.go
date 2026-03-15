package repository

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"
)

// NewPool abre um pool de conexões com o PostgreSQL e valida
// que o banco está acessível antes de retornar.
//
// pgxpool é thread-safe e reutiliza conexões automaticamente —
// ideal para servidores HTTP com múltiplas requisições simultâneas.
func NewPool(ctx context.Context, databaseURL string) (*pgxpool.Pool, error) {
	pool, err := pgxpool.New(ctx, databaseURL)
	if err != nil {
		return nil, fmt.Errorf("erro ao criar pool de conexões: %w", err)
	}

	// Ping garante que o banco está de pé antes de aceitar tráfego.
	// O Docker healthcheck do PostgreSQL já filtra inicializações lentas,
	// mas este ping serve como segunda camada de validação.
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("banco de dados inacessível: %w", err)
	}

	return pool, nil
}