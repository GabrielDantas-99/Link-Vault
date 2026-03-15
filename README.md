# link-vault

Encurtador de URLs com contagem de cliques, desenvolvido como projeto de portfólio para demonstrar conceitos práticos de Docker e desenvolvimento de APIs em Go.

---

## Índice

- [link-vault](#link-vault)
  - [Índice](#índice)
  - [Sobre o projeto](#sobre-o-projeto)
  - [Arquitetura dos serviços](#arquitetura-dos-serviços)
  - [Docker multi-stage build](#docker-multi-stage-build)
  - [Ordem de inicialização](#ordem-de-inicialização)
  - [Fluxo de redirecionamento e cache](#fluxo-de-redirecionamento-e-cache)
  - [Stack tecnológica](#stack-tecnológica)
  - [Conceitos Docker demonstrados](#conceitos-docker-demonstrados)
  - [Pré-requisitos](#pré-requisitos)
  - [Como rodar](#como-rodar)
    - [1. Clone o repositório](#1-clone-o-repositório)
    - [2. Configure as variáveis de ambiente](#2-configure-as-variáveis-de-ambiente)
    - [3. Suba os serviços](#3-suba-os-serviços)
    - [4. Verifique o status](#4-verifique-o-status)
    - [5. Popule com dados de exemplo (opcional)](#5-popule-com-dados-de-exemplo-opcional)
    - [Parar os serviços](#parar-os-serviços)
  - [Endpoints da API](#endpoints-da-api)
    - [Criar link](#criar-link)
    - [Listar links](#listar-links)
    - [Detalhe de um link](#detalhe-de-um-link)
    - [Redirecionar](#redirecionar)
    - [Deletar link](#deletar-link)
    - [Health check](#health-check)
  - [Como testar](#como-testar)
    - [Script automatizado](#script-automatizado)
    - [Testes manuais com curl](#testes-manuais-com-curl)
    - [Inspecionar o cache Redis](#inspecionar-o-cache-redis)
    - [Inspecionar o banco PostgreSQL](#inspecionar-o-banco-postgresql)
    - [Comandos úteis de operação](#comandos-úteis-de-operação)
  - [Estrutura do projeto](#estrutura-do-projeto)

---

## Sobre o projeto

O link-vault recebe uma URL longa, gera um slug curto e redireciona quem acessar esse slug para a URL original. Cada redirecionamento é registrado, permitindo consultar quantas vezes um link foi acessado.

O foco do projeto não é o domínio de negócio — é a infraestrutura. Cada decisão de configuração Docker foi tomada com critério e está documentada no próprio código.

---

## Arquitetura dos serviços

Quatro containers orquestrados pelo Docker Compose dentro de uma rede bridge isolada. O Nginx é o único ponto exposto para o host — toda a comunicação entre os demais serviços ocorre pela rede interna `link-vault-net`, onde cada container é endereçável pelo seu nome de serviço.

```mermaid
graph TD
    ext["Requisição externa<br/>:80 (host)"]

    subgraph net["rede Docker — link-vault-net (bridge)"]
        nginx["Nginx<br/>proxy reverso<br/>:80 exposto"]
        api["API Go<br/>handlers + lógica<br/>:8080 interno"]
        db["PostgreSQL<br/>persistência<br/>:5432 interno"]
        redis["Redis<br/>cache TTL<br/>:6379 interno"]
    end

    ext -->|"HTTP :80"| nginx
    nginx -->|"proxy_pass :8080"| api
    api -->|"SQL"| db
    api -->|"GET / SET"| redis
```

> **Por que apenas o Nginx fica exposto?** Manter `expose` (interno) na API e `ports` (externo) somente no Nginx força todo o tráfego a passar pelo proxy. Isso centraliza logs, possibilita adicionar TLS e rate limiting sem tocar no código da aplicação.

---

## Docker multi-stage build

O `Dockerfile` usa dois estágios encadeados. O primeiro compila o binário Go com o toolchain completo. O segundo copia apenas o binário para uma imagem Alpine mínima, descartando tudo que foi usado na compilação.

```mermaid
flowchart LR
    subgraph builder["estágio 1 — builder  (~250 MB)"]
        direction TB
        b1["COPY go.mod go.sum<br/><i>camada cacheável</i>"]
        b2["RUN go mod download<br/><i>só re-executa se go.mod mudar</i>"]
        b3["COPY . .<br/>RUN go build<br/><i>CGO_ENABLED=0  -ldflags='-s -w'</i>"]
        b1 --> b2 --> b3
    end

    subgraph runtime["estágio 2 — runtime  (~18 MB)"]
        direction TB
        r1["RUN adduser appuser<br/><i>usuário não-root</i>"]
        r2["COPY --from=builder ./link-vault<br/><i>só o binário, sem toolchain</i>"]
        r3["ENTRYPOINT ./link-vault<br/><i>recebe SIGTERM corretamente</i>"]
        r1 --> r2 --> r3
    end

    b3 -->|"binário copiado"| r2
```

> **Por que copiar `go.mod` antes do código-fonte?** O Docker recria uma camada apenas quando seu conteúdo muda. Ao copiar `go.mod` e `go.sum` primeiro e rodar `go mod download` em seguida, as dependências ficam numa camada própria. Se só o código mudar (sem alterar dependências), essa camada é reutilizada do cache — o build seguinte pula o download e fica minutos mais rápido.

> **O que é `CGO_ENABLED=0`?** Desabilita o CGO, que é a ponte entre Go e bibliotecas C. Com CGO desligado, o compilador gera um binário estático — sem dependências de `glibc` ou qualquer outra biblioteca do sistema operacional. Isso permite rodar o binário em qualquer imagem Linux, inclusive no `scratch` (imagem vazia).

> **O que são `-ldflags="-s -w"`?** Flags passadas ao linker Go. `-s` remove a tabela de símbolos e `-w` remove as informações de debug do DWARF. O binário continua funcionando normalmente, mas fica ~30% menor.

---

## Ordem de inicialização

O `depends_on` com `condition: service_healthy` garante que cada serviço só sobe após seus pré-requisitos estarem prontos. Sem isso, a API tentaria conectar ao banco antes do PostgreSQL terminar de inicializar e falharia.

```mermaid
sequenceDiagram
    participant D as Docker Compose
    participant DB as db (PostgreSQL)
    participant C as cache (Redis)
    participant A as api (Go)
    participant P as proxy (Nginx)

    D->>DB: docker compose up
    D->>C: docker compose up

    loop healthcheck a cada 5s
        DB-->>D: pg_isready...
    end
    DB-->>D: healthy ✓

    loop healthcheck a cada 5s
        C-->>D: redis-cli ping...
    end
    C-->>D: healthy ✓

    D->>A: inicia (ambos healthy)

    loop healthcheck a cada 10s
        A-->>D: GET /health...
    end
    A-->>D: healthy ✓

    D->>P: inicia (api healthy)
    P-->>D: pronto
```

> **Como o healthcheck do banco funciona?** O comando `pg_isready -U vault -d linkvault` verifica se o PostgreSQL está aceitando conexões naquele usuário e banco específicos — não apenas se o processo está rodando. Isso evita a situação em que o container sobe mas o banco ainda está inicializando os arquivos de dados.

> **E o healthcheck da API?** O comando `wget -qO- http://localhost:8080/health` chama o endpoint `/health` da própria API. Se a API conseguiu conectar ao banco e ao Redis durante a inicialização, esse endpoint responde. Se falhou, o container é marcado como `unhealthy` e o Nginx não sobe.

---

## Fluxo de redirecionamento e cache

O Redis funciona como uma camada de aceleração para o endpoint mais chamado do sistema. A cada redirecionamento, o slug é resolvido primeiro no Redis. Só em caso de cache miss o banco é consultado.

```mermaid
flowchart TD
    req["GET /{slug}"]
    nginx["Nginx<br/>proxy_pass"]
    handler["handler Redirect"]
    cacheGet["cache.Get(slug)<br/>consulta Redis"]

    hit["302 redirect<br/>resposta imediata"]
    miss["repo.GetBySlug<br/>consulta PostgreSQL"]
    notfound["404 Not Found"]
    cacheSet["cache.Set(slug, url, TTL)<br/>armazena para próximas requisições"]
    redirect["302 redirect"]
    async_click["recordClickAsync<br/>goroutine com context.Background()"]

    req --> nginx --> handler --> cacheGet

    cacheGet -->|"HIT"| hit
    cacheGet -->|"MISS"| miss

    miss -->|"não encontrado"| notfound
    miss -->|"encontrado"| cacheSet --> redirect

    hit --> async_click
    redirect --> async_click
```

> **Por que o clique é registrado de forma assíncrona?** O contexto de uma requisição HTTP em Go é cancelado assim que o handler retorna. Se a goroutine usasse `r.Context()`, o `INSERT` na tabela `clicks` poderia falhar silenciosamente porque o contexto já estaria cancelado no momento da execução. Usar `context.Background()` cria um contexto independente, garantindo que o clique seja registrado independentemente do ciclo de vida da requisição.

> **O que acontece quando o Redis está fora do ar?** O sistema continua funcionando. Uma falha em `cache.Get` ou `cache.Set` é logada mas não interrompe o fluxo — todas as requisições caem no banco. O cache é uma otimização, não uma dependência crítica do redirecionamento.

> **Qual é o TTL padrão do cache?** 1 hora, configurável pela variável `CACHE_TTL_SECONDS` no `.env`. Após esse tempo, a chave expira automaticamente no Redis e a próxima requisição faz cache miss, consultando o banco e renovando o TTL.

---

## Stack tecnológica

| Componente | Tecnologia    | Justificativa                                           |
| ---------- | ------------- | ------------------------------------------------------- |
| API        | Go 1.22       | Binário estático, imagem final ~18MB, `net/http` nativo |
| Banco      | PostgreSQL 16 | Relacional, suporte a `generate_series` para seeds      |
| Cache      | Redis 7       | Estrutura de dados em memória, TTL nativo por chave     |
| Proxy      | Nginx alpine  | Proxy reverso leve, único ponto de entrada              |
| Container  | Docker 24+    | Orquestração com docker compose                         |

---

## Conceitos Docker demonstrados

| Conceito                       | Onde aparece                                                   |
| ------------------------------ | -------------------------------------------------------------- |
| **Multi-stage build**          | `Dockerfile` — estágio builder (Go) + runtime (alpine)         |
| **Imagem mínima**              | Imagem final ~18MB vs ~250MB da imagem base do Go              |
| **Volumes nomeados**           | `postgres_data`, `redis_data` — dados persistem entre restarts |
| **Bind mount somente leitura** | Migration SQL montada em `/docker-entrypoint-initdb.d/`        |
| **Healthcheck**                | `db`, `cache` e `api` com comandos de verificação próprios     |
| **depends_on + condition**     | `api` aguarda `db` e `cache` estarem `healthy`                 |
| **expose vs ports**            | `api` usa `expose` (interno); `proxy` usa `ports` (externo)    |
| **Rede bridge customizada**    | `link-vault-net` — DNS interno por nome de serviço             |
| **Variáveis de ambiente**      | `.env` carregado pelo compose, sem hardcode                    |
| **Usuário não-root**           | Container da API roda como `appuser`                           |
| **Cache de camadas**           | `COPY go.mod go.sum` antes do código — dependências cacheadas  |
| **restart policy**             | `unless-stopped` em todos os serviços                          |

---

## Pré-requisitos

- [Docker Desktop](https://www.docker.com/products/docker-desktop/) com Docker Compose v2
- Git

Verifique a instalação:

```powershell
docker --version
docker compose version
```

---

## Como rodar

### 1. Clone o repositório

```powershell
git clone https://github.com/seu-usuario/link-vault.git
cd link-vault
```

### 2. Configure as variáveis de ambiente

```powershell
copy .env.example .env
```

O `.env` já vem preenchido com valores para desenvolvimento local. Não é necessário alterar nada para rodar.

### 3. Suba os serviços

```powershell
docker compose up --build
```

Na primeira execução o Docker vai:

1. Baixar as imagens do PostgreSQL, Redis e Nginx
2. Compilar a imagem da API Go (multi-stage build)
3. Criar os volumes e a rede
4. Inicializar o banco com as tabelas (`migrations/001_create_tables.sql`)
5. Subir os 4 containers em ordem respeitando os healthchecks

Aguarde até ver no terminal:

```
link-vault-api  | conexão com PostgreSQL estabelecida
link-vault-api  | conexão com Redis estabelecida
link-vault-api  | link-vault API listening on :8080
```

### 4. Verifique o status

```powershell
docker compose ps
```

Todos os serviços devem aparecer como `running (healthy)`:

```
NAME                 STATUS
link-vault-db        running (healthy)
link-vault-cache     running (healthy)
link-vault-api       running (healthy)
link-vault-proxy     running
```

### 5. Popule com dados de exemplo (opcional)

```powershell
Get-Content scripts/seed.sql | docker exec -i link-vault-db psql -U vault -d linkvault
```

### Parar os serviços

```powershell
# Para os containers (dados preservados)
docker compose down

# Para e remove os volumes (apaga o banco)
docker compose down -v
```

---

## Endpoints da API

Base URL: `http://localhost` (via Nginx na porta 80)

### Criar link

```
POST /api/links
```

Body:

```json
{
  "url": "https://exemplo.com/url-muito-longa",
  "slug": "meu-link"
}
```

O campo `slug` é opcional. Se omitido, um slug de 6 caracteres é gerado automaticamente.

Resposta `201 Created`:

```json
{
  "slug": "meu-link",
  "short_url": "http://localhost/meu-link",
  "original_url": "https://exemplo.com/url-muito-longa",
  "clicks": 0,
  "created_at": "2024-01-15T10:30:00Z"
}
```

### Listar links

```
GET /api/links
```

Resposta `200 OK`: array com todos os links e total de cliques de cada um.

### Detalhe de um link

```
GET /api/links/{slug}
```

Resposta `200 OK`: link com total de cliques acumulado.

### Redirecionar

```
GET /{slug}
```

Resposta `302 Found`: redireciona para a URL original e registra o clique.

### Deletar link

```
DELETE /api/links/{slug}
```

Resposta `204 No Content`. Remove o link e invalida o cache.

### Health check

```
GET /health
```

Resposta `200 OK`:

```json
{ "status": "ok" }
```

---

## Como testar

### Script automatizado

```powershell
.\scripts\test.ps1
```

O script cria links, testa redirecionamento, valida erros e limpa após si mesmo. Saída esperada ao final:

```
══════════════════════════════════════
  Resultado: 22 passed  |  0 failed
══════════════════════════════════════
```

### Testes manuais com curl

**Criar um link:**

```powershell
curl -X POST http://localhost/api/links `
  -H "Content-Type: application/json" `
  -d '{"url": "https://go.dev/doc"}'
```

**Acessar o link encurtado** (copie o slug da resposta anterior):

```powershell
curl -v http://localhost/SEU-SLUG
# Procure por: Location: https://go.dev/doc
```

**Ver cliques acumulados:**

```powershell
curl http://localhost/api/links/SEU-SLUG
```

**Listar todos os links:**

```powershell
curl http://localhost/api/links
```

### Inspecionar o cache Redis

```powershell
# Conecta no container do Redis
docker exec -it link-vault-cache redis-cli

# Lista todas as chaves em cache
KEYS *

# Vê o valor e o TTL de uma chave
GET link:SEU-SLUG
TTL link:SEU-SLUG

# Limpa o cache (força cache miss no próximo acesso)
FLUSHALL
```

### Inspecionar o banco PostgreSQL

```powershell
# Conecta no container do banco
docker exec -it link-vault-db psql -U vault -d linkvault

# Lista os links
SELECT slug, original_url, created_at FROM links;

# Conta cliques por link
SELECT l.slug, COUNT(c.id) AS cliques
FROM links l
LEFT JOIN clicks c ON c.link_id = l.id
GROUP BY l.id
ORDER BY cliques DESC;

# Sai do psql
\q
```

### Comandos úteis de operação

```powershell
# Logs em tempo real de todos os serviços
docker compose logs -f

# Logs apenas da API
docker compose logs -f api

# Uso de CPU e memória de cada container
docker stats

# Inspecionar a rede interna
docker network inspect link-vault-net

# Listar volumes
docker volume ls

# Reconstruir apenas a imagem da API após mudança de código
docker compose up --build api -d
```

---

## Estrutura do projeto

```
link-vault/
├── main.go                          # entry point — inicializa e conecta tudo
├── Dockerfile                       # multi-stage: builder Go + runtime alpine
├── docker-compose.yml               # orquestração dos 4 serviços
├── .env.example                     # modelo de variáveis de ambiente
├── .dockerignore                    # arquivos excluídos do contexto de build
│
├── internal/
│   ├── config/
│   │   └── config.go                # leitura de variáveis de ambiente
│   ├── model/
│   │   └── link.go                  # structs Link, CreateLinkRequest, LinkResponse
│   ├── repository/
│   │   ├── postgres.go              # pool de conexões pgxpool
│   │   └── link_repository.go      # CRUD SQL — Insert, GetBySlug, ListAll, Delete
│   ├── cache/
│   │   ├── redis.go                 # cliente Redis
│   │   └── link_cache.go           # Get, Set, Delete com prefixo "link:"
│   └── handler/
│       ├── helpers.go               # writeJSON, writeError, generateSlug, isValidURL
│       └── link_handler.go         # Create, Redirect, List, Get, Delete
│
├── migrations/
│   └── 001_create_tables.sql        # tabelas links e clicks com índices
│
├── nginx/
│   └── nginx.conf                   # proxy reverso para api:8080
│
└── scripts/
    ├── seed.sql                     # 5 links + histórico de cliques simulado
    ├── test.ps1                     # testes automatizados (Windows / PowerShell)
    └── test.sh                      # testes automatizados (Linux / macOS)
```
