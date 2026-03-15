# ══════════════════════════════════════════════════════════════
#   ESTÁGIO 1 — builder
#                                                               
#   Imagem completa com o toolchain Go para compilar o código.
#   Este estágio NÃO vai para produção — é descartado após
#   o build. O tamanho aqui não importa.
# ══════════════════════════════════════════════════════════════
FROM golang:1.26.1-alpine AS builder

# Instala certificados TLS — necessário para o Go baixar módulos
# e para a aplicação fazer requisições HTTPS em tempo de execução
RUN apk add --no-cache ca-certificates git

WORKDIR /app

# ── Copia os arquivos de dependências primeiro ──────────────────
# Técnica de cache de camadas: o Docker re-executa o go mod download
# APENAS se go.mod ou go.sum mudarem. Se só o código-fonte mudar,
# esta camada é reutilizada do cache — build muito mais rápido.
COPY go.mod go.sum ./
RUN go mod download

# ── Copia o código-fonte e compila ─────────────────────────────
COPY . .

# Flags de build explicadas:
#   CGO_ENABLED=0  → desabilita CGO para gerar binário estático
#                    (sem dependências de bibliotecas C do SO)
#   GOOS=linux     → compila para Linux independente do SO do host
#   -ldflags "-s -w" → remove tabela de símbolos e info de debug
#                      reduz o tamanho do binário em ~30%
#   -o link-vault  → nome do binário gerado
RUN CGO_ENABLED=0 GOOS=linux go build \
    -ldflags="-s -w" \
    -o link-vault \
    .


# ══════════════════════════════════════════════════════════════
#   ESTÁGIO 2 — runtime
#                                                               
#   Imagem mínima: só o binário compilado + certificados TLS.
#   Resultado: imagem final ~15MB vs ~300MB com a imagem
#   completa do Go.
# ══════════════════════════════════════════════════════════════
FROM alpine:3.19

# Certificados TLS necessários para a API fazer requisições HTTPS
RUN apk add --no-cache ca-certificates

# ── Usuário não-root ────────────────────────────────────────────
# Boa prática de segurança: containers não devem rodar como root.
# Se a aplicação for comprometida, o atacante não tem privilégios
# de administrador no container.
RUN addgroup -S appgroup && adduser -S appuser -G appgroup

WORKDIR /app

# Copia APENAS o binário compilado do estágio anterior.
# Nenhum código-fonte, nenhum toolchain Go, nenhuma dependência
# de build chega na imagem final.
COPY --from=builder /app/link-vault .

# Ajusta o dono do binário para o usuário não-root
RUN chown appuser:appgroup link-vault

USER appuser

EXPOSE 8080

# ENTRYPOINT garante que o processo receba sinais do Docker
# corretamente (SIGTERM para graceful shutdown)
ENTRYPOINT ["./link-vault"]