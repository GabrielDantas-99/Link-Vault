-- ============================================================
--  001_create_tables.sql
--  Executado uma única vez na inicialização do banco.
--  O PostgreSQL rodando no Docker executa automaticamente
--  todos os .sql presentes em /docker-entrypoint-initdb.d/
-- ============================================================

-- Tabela principal: um registro por URL encurtado
CREATE TABLE IF NOT EXISTS links (
    id           BIGSERIAL    PRIMARY KEY,
    slug         VARCHAR(20)  NOT NULL UNIQUE,
    original_url TEXT         NOT NULL,
    created_at   TIMESTAMPTZ  NOT NULL DEFAULT NOW()
);

-- Índice para busca por slug (endpoint de redirecionamento é o mais chamado)
CREATE INDEX IF NOT EXISTS idx_links_slug ON links (slug);

-- Tabela de cliques: um registro por acesso ao link encurtado
CREATE TABLE IF NOT EXISTS clicks (
    id         BIGSERIAL   PRIMARY KEY,
    link_id    BIGINT      NOT NULL REFERENCES links (id) ON DELETE CASCADE,
    clicked_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- Índice para agregar cliques por link com eficiência
CREATE INDEX IF NOT EXISTS idx_clicks_link_id ON clicks (link_id);