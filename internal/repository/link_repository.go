package repository

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/link-vault/internal/model"
)

// ErrNotFound é retornado quando um link não existe no banco.
// Usar um erro tipado permite que os handlers respondam com 404
// sem precisar conhecer detalhes do pgx.
var ErrNotFound = errors.New("link não encontrado")

// ErrSlugConflict é retornado quando o slug já existe.
var ErrSlugConflict = errors.New("slug já está em uso")

// LinkRepository encapsula todas as operações de banco
// relacionadas a links e cliques.
type LinkRepository struct {
	pool *pgxpool.Pool
}

// NewLinkRepository cria um repositório usando o pool existente.
func NewLinkRepository(pool *pgxpool.Pool) *LinkRepository {
	return &LinkRepository{pool: pool}
}

// ── CREATE ────────────────────────────────────────────────────────

// Insert persiste um novo link e retorna o registro completo com ID e CreatedAt.
func (r *LinkRepository) Insert(ctx context.Context, slug, originalURL string) (*model.Link, error) {
	query := `
		INSERT INTO links (slug, original_url)
		VALUES ($1, $2)
		RETURNING id, slug, original_url, created_at`

	link := &model.Link{}

	err := r.pool.QueryRow(ctx, query, slug, originalURL).Scan(
		&link.ID,
		&link.Slug,
		&link.OriginalURL,
		&link.CreatedAt,
	)
	if err != nil {
		// pgx retorna um erro específico para violação de unique constraint
		if isUniqueViolation(err) {
			return nil, ErrSlugConflict
		}
		return nil, fmt.Errorf("insert link: %w", err)
	}

	return link, nil
}

// ── READ ──────────────────────────────────────────────────────────

// GetBySlug busca um link pelo slug e retorna ErrNotFound se não existir.
// É o método mais chamado — acionado a cada redirecionamento.
func (r *LinkRepository) GetBySlug(ctx context.Context, slug string) (*model.Link, error) {
	query := `
		SELECT id, slug, original_url, created_at
		FROM links
		WHERE slug = $1`

	link := &model.Link{}

	err := r.pool.QueryRow(ctx, query, slug).Scan(
		&link.ID,
		&link.Slug,
		&link.OriginalURL,
		&link.CreatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, fmt.Errorf("get link by slug: %w", err)
	}

	return link, nil
}

// GetBySlugWithClicks busca o link e agrega o total de cliques em uma query só.
// Usado no endpoint de detalhes — não é necessário no redirecionamento.
func (r *LinkRepository) GetBySlugWithClicks(ctx context.Context, slug string) (*model.Link, error) {
	query := `
		SELECT l.id, l.slug, l.original_url, l.created_at,
		       COUNT(c.id) AS clicks
		FROM links l
		LEFT JOIN clicks c ON c.link_id = l.id
		WHERE l.slug = $1
		GROUP BY l.id`

	link := &model.Link{}

	err := r.pool.QueryRow(ctx, query, slug).Scan(
		&link.ID,
		&link.Slug,
		&link.OriginalURL,
		&link.CreatedAt,
		&link.Clicks,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, fmt.Errorf("get link with clicks: %w", err)
	}

	return link, nil
}

// ListAll retorna todos os links com seus totais de cliques,
// ordenados do mais recente para o mais antigo.
func (r *LinkRepository) ListAll(ctx context.Context) ([]*model.Link, error) {
	query := `
		SELECT l.id, l.slug, l.original_url, l.created_at,
		       COUNT(c.id) AS clicks
		FROM links l
		LEFT JOIN clicks c ON c.link_id = l.id
		GROUP BY l.id
		ORDER BY l.created_at DESC`

	rows, err := r.pool.Query(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("list links: %w", err)
	}
	defer rows.Close()

	var links []*model.Link

	for rows.Next() {
		link := &model.Link{}
		if err := rows.Scan(
			&link.ID,
			&link.Slug,
			&link.OriginalURL,
			&link.CreatedAt,
			&link.Clicks,
		); err != nil {
			return nil, fmt.Errorf("scan link row: %w", err)
		}
		links = append(links, link)
	}

	// rows.Err() captura erros que ocorrem durante a iteração
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate link rows: %w", err)
	}

	return links, nil
}

// ── DELETE ────────────────────────────────────────────────────────

// Delete remove um link pelo slug.
// Os cliques são removidos automaticamente pelo ON DELETE CASCADE da migration.
func (r *LinkRepository) Delete(ctx context.Context, slug string) error {
	query := `DELETE FROM links WHERE slug = $1`

	result, err := r.pool.Exec(ctx, query, slug)
	if err != nil {
		return fmt.Errorf("delete link: %w", err)
	}

	// RowsAffected retorna 0 se o slug não existia
	if result.RowsAffected() == 0 {
		return ErrNotFound
	}

	return nil
}

// ── CLICKS ────────────────────────────────────────────────────────

// RecordClick insere um registro na tabela clicks para o link informado.
// Chamado a cada redirecionamento bem-sucedido.
func (r *LinkRepository) RecordClick(ctx context.Context, linkID int64) error {
	query := `INSERT INTO clicks (link_id) VALUES ($1)`

	_, err := r.pool.Exec(ctx, query, linkID)
	if err != nil {
		return fmt.Errorf("record click: %w", err)
	}

	return nil
}

// ── HELPERS ───────────────────────────────────────────────────────

// isUniqueViolation detecta violação de constraint única do PostgreSQL.
// O código de erro "23505" é o código SQLSTATE padrão para unique_violation.
func isUniqueViolation(err error) bool {
	// pgx wraps database errors in *pgconn.PgError
	var pgErr interface{ SQLState() string }
	if errors.As(err, &pgErr) {
		return pgErr.SQLState() == "23505"
	}
	return false
}