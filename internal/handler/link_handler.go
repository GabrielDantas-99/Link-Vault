package handler

import (
	"context"
	"errors"
	"log"
	"net/http"
	"regexp"

	"github.com/link-vault/internal/cache"
	"github.com/link-vault/internal/model"
	"github.com/link-vault/internal/repository"
)

// slugPattern aceita apenas letras, números e hífens — entre 3 e 20 caracteres.
var slugPattern = regexp.MustCompile(`^[a-zA-Z0-9-]{3,20}$`)

// LinkHandler agrupa os handlers HTTP e suas dependências.
// É instanciado uma vez em main.go e seus métodos são registrados no mux.
type LinkHandler struct {
	repo    *repository.LinkRepository
	cache   *cache.LinkCache
	baseURL string
	slugLen int
}

// NewLinkHandler cria um handler com todas as dependências injetadas.
func NewLinkHandler(
	repo *repository.LinkRepository,
	cache *cache.LinkCache,
	baseURL string,
	slugLen int,
) *LinkHandler {
	return &LinkHandler{
		repo:    repo,
		cache:   cache,
		baseURL: baseURL,
		slugLen: slugLen,
	}
}

// ── POST /api/links ───────────────────────────────────────────────────────────
//
// Cria um novo link encurtado. O slug pode ser enviado no body (customizado)
// ou gerado automaticamente se omitido.
//
// Body: {"url": "https://...", "slug": "opcional"}
// Resposta 201: LinkResponse completo
func (h *LinkHandler) Create(w http.ResponseWriter, r *http.Request) {
	var req model.CreateLinkRequest
	if !decodeJSON(w, r, &req) {
		return
	}

	if req.URL == "" {
		writeError(w, http.StatusBadRequest, "campo 'url' é obrigatório")
		return
	}
	if !isValidURL(req.URL) {
		writeError(w, http.StatusBadRequest, "url inválida — deve começar com http:// ou https://")
		return
	}

	slug := req.Slug
	if slug != "" {
		if !slugPattern.MatchString(slug) {
			writeError(w, http.StatusBadRequest, "slug inválido — use apenas letras, números e hífens (3–20 caracteres)")
			return
		}
	} else {
		var err error
		slug, err = generateSlug(h.slugLen)
		if err != nil {
			log.Printf("generateSlug error: %v", err)
			writeError(w, http.StatusInternalServerError, "erro ao gerar slug")
			return
		}
	}

	link, err := h.repo.Insert(r.Context(), slug, req.URL)
	if err != nil {
		if errors.Is(err, repository.ErrSlugConflict) {
			writeError(w, http.StatusConflict, "slug já está em uso — escolha outro ou omita para gerar automaticamente")
			return
		}
		log.Printf("repo.Insert error: %v", err)
		writeError(w, http.StatusInternalServerError, "erro ao salvar link")
		return
	}

	// Popula o cache imediatamente — o primeiro acesso já é servido do Redis
	if err := h.cache.Set(r.Context(), link.Slug, link.OriginalURL); err != nil {
		log.Printf("cache.Set warning: %v", err)
	}

	writeJSON(w, http.StatusCreated, h.toResponse(link))
}

// ── GET /{slug} ───────────────────────────────────────────────────────────────
//
// Redireciona para a URL original do slug.
// Consulta o cache primeiro; cai no banco apenas em cache miss.
// Registra o clique de forma assíncrona para não atrasar o redirecionamento.
//
// Resposta 302: Location → URL original
func (h *LinkHandler) Redirect(w http.ResponseWriter, r *http.Request) {
	slug := r.PathValue("slug")

	// Tenta o cache primeiro
	originalURL, err := h.cache.Get(r.Context(), slug)
	if err == nil {
		// Cache HIT — redireciona imediatamente
		h.recordClickAsync(slug)
		http.Redirect(w, r, originalURL, http.StatusFound)
		return
	}

	if !errors.Is(err, cache.ErrCacheMiss) {
		log.Printf("cache.Get error for slug %q: %v", slug, err)
	}

	// Cache MISS — consulta o banco
	link, err := h.repo.GetBySlug(r.Context(), slug)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			writeError(w, http.StatusNotFound, "link não encontrado")
			return
		}
		log.Printf("repo.GetBySlug error: %v", err)
		writeError(w, http.StatusInternalServerError, "erro ao buscar link")
		return
	}

	// Armazena no cache para as próximas requisições
	if err := h.cache.Set(r.Context(), link.Slug, link.OriginalURL); err != nil {
		log.Printf("cache.Set warning after miss: %v", err)
	}

	h.recordClickAsync(slug)
	http.Redirect(w, r, link.OriginalURL, http.StatusFound)
}

// ── GET /api/links ────────────────────────────────────────────────────────────
//
// Lista todos os links com seus totais de cliques.
//
// Resposta 200: []LinkResponse
func (h *LinkHandler) List(w http.ResponseWriter, r *http.Request) {
	links, err := h.repo.ListAll(r.Context())
	if err != nil {
		log.Printf("repo.ListAll error: %v", err)
		writeError(w, http.StatusInternalServerError, "erro ao listar links")
		return
	}

	// Retorna array vazio em vez de null quando não há links
	resp := make([]model.LinkResponse, 0, len(links))
	for _, l := range links {
		resp = append(resp, h.toResponse(l))
	}

	writeJSON(w, http.StatusOK, resp)
}

// ── GET /api/links/{slug} ─────────────────────────────────────────────────────
//
// Retorna os detalhes de um link específico com total de cliques.
//
// Resposta 200: LinkResponse
func (h *LinkHandler) Get(w http.ResponseWriter, r *http.Request) {
	slug := r.PathValue("slug")

	link, err := h.repo.GetBySlugWithClicks(r.Context(), slug)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			writeError(w, http.StatusNotFound, "link não encontrado")
			return
		}
		log.Printf("repo.GetBySlugWithClicks error: %v", err)
		writeError(w, http.StatusInternalServerError, "erro ao buscar link")
		return
	}

	writeJSON(w, http.StatusOK, h.toResponse(link))
}

// ── DELETE /api/links/{slug} ──────────────────────────────────────────────────
//
// Remove um link e invalida seu cache.
//
// Resposta 204: sem body
func (h *LinkHandler) Delete(w http.ResponseWriter, r *http.Request) {
	slug := r.PathValue("slug")

	if err := h.repo.Delete(r.Context(), slug); err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			writeError(w, http.StatusNotFound, "link não encontrado")
			return
		}
		log.Printf("repo.Delete error: %v", err)
		writeError(w, http.StatusInternalServerError, "erro ao deletar link")
		return
	}

	// Invalida o cache para que requisições futuras não sirvam dados stale
	if err := h.cache.Delete(r.Context(), slug); err != nil {
		log.Printf("cache.Delete warning: %v", err)
	}

	w.WriteHeader(http.StatusNoContent)
}

// ── Helpers privados ──────────────────────────────────────────────────────────

// toResponse converte um model.Link no payload de resposta ao cliente,
// adicionando a short_url completa a partir da base URL configurada.
func (h *LinkHandler) toResponse(link *model.Link) model.LinkResponse {
	return model.LinkResponse{
		Slug:        link.Slug,
		ShortURL:    h.baseURL + "/" + link.Slug,
		OriginalURL: link.OriginalURL,
		Clicks:      link.Clicks,
		CreatedAt:   link.CreatedAt,
	}
}

// recordClickAsync registra o clique em uma goroutine separada para não
// bloquear o redirecionamento.
//
// Usa context.Background() em vez do contexto da requisição porque o
// contexto HTTP é cancelado assim que o handler retorna — a goroutine
// continuaria com um contexto já cancelado e o INSERT falharia.
func (h *LinkHandler) recordClickAsync(slug string) {
	go func() {
		ctx := context.Background()

		link, err := h.repo.GetBySlug(ctx, slug)
		if err != nil {
			log.Printf("recordClick GetBySlug error [%s]: %v", slug, err)
			return
		}
		if err := h.repo.RecordClick(ctx, link.ID); err != nil {
			log.Printf("recordClick error [%s]: %v", slug, err)
		}
	}()
}