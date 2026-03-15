#!/usr/bin/env bash
# ──────────────────────────────────────────────────────────────
#  test.sh — Testa todos os endpoints da API link-vault
#
#  Como executar:
#    chmod +x scripts/test.sh
#    ./scripts/test.sh
#
#  Para testar contra outra URL base:
#    BASE_URL=http://localhost:8080 ./scripts/test.sh
# ──────────────────────────────────────────────────────────────

set -euo pipefail

BASE_URL="${BASE_URL:-http://localhost}"
PASS=0
FAIL=0
SLUG=""

# ── Cores ──────────────────────────────────────────────────────
GREEN='\033[0;32m'
RED='\033[0;31m'
CYAN='\033[0;36m'
YELLOW='\033[1;33m'
NC='\033[0m'

# ── Helpers ────────────────────────────────────────────────────
header()     { echo -e "\n${CYAN}━━━  $1  ━━━${NC}"; }
pass()       { echo -e "  ${GREEN}[PASS]${NC} $1"; ((PASS++)); }
fail()       { echo -e "  ${RED}[FAIL]${NC} $1${2:+ — $2}"; ((FAIL++)); }

# Faz uma requisição e retorna "STATUS|||BODY"
api() {
    local method="$1"
    local path="$2"
    local body="${3:-}"
    
    if [[ -n "$body" ]]; then
        curl -s -o /tmp/lv_body -w "%{http_code}" \
        -X "$method" "$BASE_URL$path" \
        -H "Content-Type: application/json" \
        -d "$body" \
        --max-redirs 0 2>/dev/null || true
    else
        curl -s -o /tmp/lv_body -w "%{http_code}" \
        -X "$method" "$BASE_URL$path" \
        -H "Content-Type: application/json" \
        --max-redirs 0 2>/dev/null || true
    fi
}

status() { cat /tmp/lv_status 2>/dev/null || echo 0; }
body()   { cat /tmp/lv_body   2>/dev/null || echo ""; }

req() {
    local method="$1"
    local path="$2"
    local data="${3:-}"
    local code
    code=$(api "$method" "$path" "$data")
    echo "$code" > /tmp/lv_status
}

# ── Início dos testes ──────────────────────────────────────────
echo ""
echo -e "${YELLOW}╔══════════════════════════════════════════╗${NC}"
echo -e "${YELLOW}║      link-vault — Teste de Endpoints     ║${NC}"
echo -e "${YELLOW}║  Alvo: $BASE_URL${NC}"
echo -e "${YELLOW}╚══════════════════════════════════════════╝${NC}"

# ── 1. Health check ────────────────────────────────────────────
header "Health check"

req GET /health
[[ $(status) == "200" ]] && pass "GET /health retorna 200" || fail "GET /health retorna 200" "status: $(status)"
[[ $(body) == *'"status"'*'"ok"'* ]] && pass "Body contém status ok" || fail "Body contém status ok" "body: $(body)"

# ── 2. Criar link com slug automático ─────────────────────────
header "POST /api/links — slug automático"

req POST /api/links '{"url":"https://go.dev"}'
[[ $(status) == "201" ]] && pass "POST /api/links retorna 201" || fail "POST /api/links retorna 201" "status: $(status) — $(body)"

SLUG=$(body | grep -o '"slug":"[^"]*"' | cut -d'"' -f4)
SHORT=$(body | grep -o '"short_url":"[^"]*"' | cut -d'"' -f4)

[[ -n "$SLUG" ]]  && pass "Resposta contém slug ($SLUG)"      || fail "Resposta contém slug"
[[ -n "$SHORT" ]] && pass "Resposta contém short_url ($SHORT)" || fail "Resposta contém short_url"

# ── 3. Criar link com slug customizado ────────────────────────
header "POST /api/links — slug customizado"

req POST /api/links '{"url":"https://docker.com","slug":"docker-test"}'
[[ $(status) == "201" ]] && pass "POST com slug customizado retorna 201" || fail "POST com slug customizado retorna 201" "status: $(status)"

# ── 4. Conflito de slug ────────────────────────────────────────
header "POST /api/links — conflito de slug"

req POST /api/links '{"url":"https://outro.com","slug":"docker-test"}'
[[ $(status) == "409" ]] && pass "Slug duplicado retorna 409 Conflict" || fail "Slug duplicado retorna 409 Conflict" "status: $(status)"

# ── 5. Validações ──────────────────────────────────────────────
header "POST /api/links — validações"

req POST /api/links '{"url":"nao-e-uma-url"}'
[[ $(status) == "400" ]] && pass "URL inválida retorna 400" || fail "URL inválida retorna 400" "status: $(status)"

req POST /api/links '{"url":""}'
[[ $(status) == "400" ]] && pass "URL vazia retorna 400" || fail "URL vazia retorna 400" "status: $(status)"

# ── 6. Listar todos os links ───────────────────────────────────
header "GET /api/links"

req GET /api/links
[[ $(status) == "200" ]] && pass "GET /api/links retorna 200" || fail "GET /api/links retorna 200" "status: $(status)"

COUNT=$(body | grep -o '"slug"' | wc -l | tr -d ' ')
[[ "$COUNT" -ge 2 ]] && pass "Lista contém pelo menos 2 links ($COUNT encontrados)" || fail "Lista contém pelo menos 2 links" "encontrados: $COUNT"

# ── 7. Buscar link por slug ────────────────────────────────────
header "GET /api/links/{slug}"

if [[ -n "$SLUG" ]]; then
    req GET "/api/links/$SLUG"
    [[ $(status) == "200" ]] && pass "GET /api/links/$SLUG retorna 200" || fail "GET /api/links/$SLUG retorna 200" "status: $(status)"
    [[ $(body) == *"https://go.dev"* ]] && pass "Resposta contém a URL original" || fail "Resposta contém a URL original" "body: $(body)"
fi

req GET "/api/links/slug-inexistente-xyz"
[[ $(status) == "404" ]] && pass "Slug inexistente retorna 404" || fail "Slug inexistente retorna 404" "status: $(status)"

# ── 8. Redirecionamento ────────────────────────────────────────
header "GET /{slug} — redirecionamento"

if [[ -n "$SLUG" ]]; then
    req GET "/$SLUG"
    [[ $(status) == "302" ]] && pass "GET /$SLUG retorna 302 Found" || fail "GET /$SLUG retorna 302 Found" "status: $(status)"
fi

req GET "/slug-inexistente-xyz"
[[ $(status) == "404" ]] && pass "Redirect de slug inexistente retorna 404" || fail "Redirect de slug inexistente retorna 404" "status: $(status)"

# ── 9. Deletar link ────────────────────────────────────────────
header "DELETE /api/links/{slug}"

if [[ -n "$SLUG" ]]; then
    req DELETE "/api/links/$SLUG"
    [[ $(status) == "204" ]] && pass "DELETE retorna 204 No Content" || fail "DELETE retorna 204 No Content" "status: $(status)"
    
    req GET "/api/links/$SLUG"
    [[ $(status) == "404" ]] && pass "Slug deletado retorna 404 na busca seguinte" || fail "Slug deletado retorna 404 na busca seguinte" "status: $(status)"
fi

req DELETE "/api/links/slug-inexistente-xyz"
[[ $(status) == "404" ]] && pass "DELETE de slug inexistente retorna 404" || fail "DELETE de slug inexistente retorna 404" "status: $(status)"

# ── Resultado final ────────────────────────────────────────────
echo ""
echo -e "${YELLOW}══════════════════════════════════════${NC}"
if [[ "$FAIL" -eq 0 ]]; then
    echo -e "  ${GREEN}Resultado: $PASS passed  |  $FAIL failed${NC}"
else
    echo -e "  ${RED}Resultado: $PASS passed  |  $FAIL failed${NC}"
fi
echo -e "${YELLOW}══════════════════════════════════════${NC}"
echo ""

[[ "$FAIL" -gt 0 ]] && exit 1 || exit 0