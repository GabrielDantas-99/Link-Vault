-- ──────────────────────────────────────────────────────────────
--  seed.sql — Dados de exemplo para desenvolvimento
--
--  Como executar:
--
--  Windows (PowerShell):
--    Get-Content scripts/seed.sql | docker exec -i link-vault-db psql -U vault -d linkvault
--
--  Linux / macOS:
--    docker exec -i link-vault-db psql -U vault -d linkvault < scripts/seed.sql
-- ──────────────────────────────────────────────────────────────

-- Limpa dados existentes sem remover as tabelas
-- RESTART IDENTITY reseta os IDs (sequências) para 1
-- CASCADE garante que clicks também são removidos
TRUNCATE TABLE clicks, links RESTART IDENTITY CASCADE;

-- Insere links de exemplo
INSERT INTO links (slug, original_url) VALUES
    ('github',   'https://github.com'),
    ('google',   'https://google.com'),
    ('docker',   'https://docs.docker.com'),
    ('go-docs',  'https://go.dev/doc'),
    ('yt',       'https://youtube.com');

-- Simula histórico de cliques para fins de demonstração
-- github: 10 cliques
INSERT INTO clicks (link_id, clicked_at)
SELECT 1, NOW() - (interval '1 hour' * generate_series(1, 10));

-- google: 5 cliques
INSERT INTO clicks (link_id, clicked_at)
SELECT 2, NOW() - (interval '2 hours' * generate_series(1, 5));

-- docker: 3 cliques
INSERT INTO clicks (link_id, clicked_at)
SELECT 3, NOW() - (interval '3 hours' * generate_series(1, 3));

-- Confirma o que foi inserido
SELECT
    l.slug,
    l.original_url,
    COUNT(c.id) AS cliques
FROM links l
LEFT JOIN clicks c ON c.link_id = l.id
GROUP BY l.id
ORDER BY l.id;