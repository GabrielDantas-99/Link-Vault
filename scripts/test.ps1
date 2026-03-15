# ──────────────────────────────────────────────────────────────
#  test.ps1 — Testa todos os endpoints da API link-vault
#
#  Como executar (PowerShell no Windows):
#    .\scripts\test.ps1
#
#  Para testar contra outra URL base:
#    .\scripts\test.ps1 -BaseUrl "http://localhost:8080"
# ──────────────────────────────────────────────────────────────

param(
    [string]$BaseUrl = "http://localhost"
)

# ── Helpers ────────────────────────────────────────────────────

$pass = 0
$fail = 0
$slug = ""   # guardado entre testes para reutilizar

function Write-Header([string]$title) {
    Write-Host ""
    Write-Host "━━━  $title  ━━━" -ForegroundColor Cyan
}

function Assert-Pass([string]$desc) {
    Write-Host "  [PASS] $desc" -ForegroundColor Green
    $script:pass++
}

function Assert-Fail([string]$desc, [string]$detail = "") {
    Write-Host "  [FAIL] $desc" -ForegroundColor Red
    if ($detail) { Write-Host "         $detail" -ForegroundColor DarkRed }
    $script:fail++
}

function Invoke-Api {
    param(
        [string]$Method,
        [string]$Path,
        [object]$Body = $null
    )

    $uri = "$BaseUrl$Path"
    $headers = @{ "Content-Type" = "application/json" }

    try {
        if ($Body) {
            $json = $Body | ConvertTo-Json
            $response = Invoke-WebRequest -Uri $uri -Method $Method `
                -Headers $headers -Body $json -ErrorAction Stop
        }
        else {
            $response = Invoke-WebRequest -Uri $uri -Method $Method `
                -Headers $headers -ErrorAction Stop `
                -MaximumRedirection 0  # não seguir redirects automaticamente
        }
        return $response
    }
    catch {
        # Invoke-WebRequest lança exceção em status 4xx/5xx
        # Retorna o response mesmo em erro para que os testes possam verificar o status
        if ($_.Exception.Response) {
            return $_.Exception.Response
        }
        return $null
    }
}

function Get-StatusCode($response) {
    if ($null -eq $response) { return 0 }
    if ($response.StatusCode) { return [int]$response.StatusCode }
    return 0
}

function Get-Body($response) {
    if ($null -eq $response) { return "" }
    try {
        if ($response.Content) { return $response.Content }
        $stream = $response.GetResponseStream()
        $reader = New-Object System.IO.StreamReader($stream)
        return $reader.ReadToEnd()
    }
    catch { return "" }
}

# ── Início dos testes ──────────────────────────────────────────

Write-Host ""
Write-Host "╔══════════════════════════════════════════╗" -ForegroundColor Yellow
Write-Host "║      link-vault — Teste de Endpoints     ║" -ForegroundColor Yellow
Write-Host "║  Alvo: $BaseUrl" -ForegroundColor Yellow
Write-Host "╚══════════════════════════════════════════╝" -ForegroundColor Yellow

# ── 1. Health check ────────────────────────────────────────────
Write-Header "Health check"

$r = Invoke-Api -Method GET -Path "/health"
$status = Get-StatusCode $r
$body = Get-Body $r

if ($status -eq 200) {
    Assert-Pass "GET /health retorna 200"
}
else {
    Assert-Fail "GET /health retorna 200" "status: $status"
}

if ($body -like '*"status"*"ok"*') {
    Assert-Pass "Body contém status ok"
}
else {
    Assert-Fail "Body contém status ok" "body: $body"
}

# ── 2. Criar link com slug automático ─────────────────────────
Write-Header "POST /api/links — slug automático"

$r = Invoke-Api -Method POST -Path "/api/links" -Body @{
    url = "https://go.dev"
}
$status = Get-StatusCode $r
$body = Get-Body $r

if ($status -eq 201) {
    Assert-Pass "POST /api/links retorna 201"
}
else {
    Assert-Fail "POST /api/links retorna 201" "status: $status — $body"
}

# Extrai o slug da resposta para reutilizar nos próximos testes
try {
    $parsed = $body | ConvertFrom-Json
    $script:slug = $parsed.slug
    Assert-Pass "Resposta contém slug ($($script:slug))"
    Assert-Pass "Resposta contém short_url ($($parsed.short_url))"
}
catch {
    Assert-Fail "Resposta é JSON válido" "body: $body"
}

# ── 3. Criar link com slug customizado ────────────────────────
Write-Header "POST /api/links — slug customizado"

$r = Invoke-Api -Method POST -Path "/api/links" -Body @{
    url  = "https://docker.com"
    slug = "docker-test"
}
$status = Get-StatusCode $r
$body = Get-Body $r

if ($status -eq 201) {
    Assert-Pass "POST com slug customizado retorna 201"
}
else {
    Assert-Fail "POST com slug customizado retorna 201" "status: $status"
}

# ── 4. Conflito de slug ────────────────────────────────────────
Write-Header "POST /api/links — conflito de slug"

$r = Invoke-Api -Method POST -Path "/api/links" -Body @{
    url  = "https://outro.com"
    slug = "docker-test"
}
$status = Get-StatusCode $r

if ($status -eq 409) {
    Assert-Pass "Slug duplicado retorna 409 Conflict"
}
else {
    Assert-Fail "Slug duplicado retorna 409 Conflict" "status: $status"
}

# ── 5. Validação de URL inválida ───────────────────────────────
Write-Header "POST /api/links — validações"

$r = Invoke-Api -Method POST -Path "/api/links" -Body @{ url = "nao-e-uma-url" }
$status = Get-StatusCode $r
if ($status -eq 400) {
    Assert-Pass "URL inválida retorna 400"
}
else {
    Assert-Fail "URL inválida retorna 400" "status: $status"
}

$r = Invoke-Api -Method POST -Path "/api/links" -Body @{ url = "" }
$status = Get-StatusCode $r
if ($status -eq 400) {
    Assert-Pass "URL vazia retorna 400"
}
else {
    Assert-Fail "URL vazia retorna 400" "status: $status"
}

# ── 6. Listar todos os links ───────────────────────────────────
Write-Header "GET /api/links"

$r = Invoke-Api -Method GET -Path "/api/links"
$status = Get-StatusCode $r
$body = Get-Body $r

if ($status -eq 200) {
    Assert-Pass "GET /api/links retorna 200"
}
else {
    Assert-Fail "GET /api/links retorna 200" "status: $status"
}

try {
    $list = $body | ConvertFrom-Json
    if ($list.Count -ge 2) {
        Assert-Pass "Lista contém pelo menos 2 links ($($list.Count) encontrados)"
    }
    else {
        Assert-Fail "Lista contém pelo menos 2 links" "encontrados: $($list.Count)"
    }
}
catch {
    Assert-Fail "Resposta é array JSON válido"
}

# ── 7. Buscar link por slug ────────────────────────────────────
Write-Header "GET /api/links/{slug}"

if ($script:slug) {
    $r = Invoke-Api -Method GET -Path "/api/links/$($script:slug)"
    $status = Get-StatusCode $r
    $body = Get-Body $r

    if ($status -eq 200) {
        Assert-Pass "GET /api/links/$($script:slug) retorna 200"
    }
    else {
        Assert-Fail "GET /api/links/$($script:slug) retorna 200" "status: $status"
    }

    if ($body -like "*https://go.dev*") {
        Assert-Pass "Resposta contém a URL original"
    }
    else {
        Assert-Fail "Resposta contém a URL original" "body: $body"
    }
}

$r = Invoke-Api -Method GET -Path "/api/links/slug-inexistente-xyz"
$status = Get-StatusCode $r
if ($status -eq 404) {
    Assert-Pass "Slug inexistente retorna 404"
}
else {
    Assert-Fail "Slug inexistente retorna 404" "status: $status"
}

# ── 8. Redirecionamento ────────────────────────────────────────
Write-Header "GET /{slug} — redirecionamento"

if ($script:slug) {
    $r = Invoke-Api -Method GET -Path "/$($script:slug)"
    $status = Get-StatusCode $r

    if ($status -eq 302) {
        Assert-Pass "GET /$($script:slug) retorna 302 Found"
    }
    else {
        Assert-Fail "GET /$($script:slug) retorna 302 Found" "status: $status"
    }
}

$r = Invoke-Api -Method GET -Path "/slug-inexistente-xyz"
$status = Get-StatusCode $r
if ($status -eq 404) {
    Assert-Pass "Redirect de slug inexistente retorna 404"
}
else {
    Assert-Fail "Redirect de slug inexistente retorna 404" "status: $status"
}

# ── 9. Deletar link ────────────────────────────────────────────
Write-Header "DELETE /api/links/{slug}"

if ($script:slug) {
    $r = Invoke-Api -Method DELETE -Path "/api/links/$($script:slug)"
    $status = Get-StatusCode $r

    if ($status -eq 204) {
        Assert-Pass "DELETE retorna 204 No Content"
    }
    else {
        Assert-Fail "DELETE retorna 204 No Content" "status: $status"
    }

    # Após deletar, o slug não deve mais existir
    $r = Invoke-Api -Method GET -Path "/api/links/$($script:slug)"
    $status = Get-StatusCode $r
    if ($status -eq 404) {
        Assert-Pass "Slug deletado retorna 404 na busca seguinte"
    }
    else {
        Assert-Fail "Slug deletado retorna 404 na busca seguinte" "status: $status"
    }
}

$r = Invoke-Api -Method DELETE -Path "/api/links/slug-inexistente-xyz"
$status = Get-StatusCode $r
if ($status -eq 404) {
    Assert-Pass "DELETE de slug inexistente retorna 404"
}
else {
    Assert-Fail "DELETE de slug inexistente retorna 404" "status: $status"
}

# ── Resultado final ────────────────────────────────────────────
Write-Host ""
Write-Host "══════════════════════════════════════" -ForegroundColor Yellow
Write-Host ("  Resultado: {0} passed  |  {1} failed" -f $pass, $fail) -ForegroundColor $(if ($fail -eq 0) { "Green" } else { "Red" })
Write-Host "══════════════════════════════════════" -ForegroundColor Yellow
Write-Host ""

if ($fail -gt 0) { exit 1 }