# Sonora — Arquitetura

> Rascunho v0.2 (2026-12-15). Repos separados: **`sonora-api`** (Go) e **`sonora-web`** (React). Este documento vive no repo da API porque ela é dona do contrato. O plano do site fica em `sonora-web/docs/web-01-arquitetura.md`.

## 1. Visão geral

```
┌──────────────────────┐   HTTPS (REST/JSON)    ┌───────────────────────────────┐
│  sonora-web          │ ─────────────────────▶ │  sonora-api (Go + Gin)        │
│  React SPA + PWA     │  Bearer nas rotas,     │  - REST /v1                   │
│  celular e desktop   │  cookie só em /auth    │  - auth, domínio, autorização │
└──┬───────────────────┘                        └──┬──────────┬─────────────┬───┘
   │ <img> só das capas da busca                   │ GORM     │ 1 req/s     │ OAuth
   ▼                                               ▼          ▼             ▼
┌──────────────────┐                     ┌──────────────┐ ┌────────────┐ ┌────────┐
│ Cover Art Archive│ ◀── cópia das capas │ PostgreSQL   │ │ MusicBrainz│ │ Google │
│ (capas)          │       │ (verdade)    │ │ (catálogo) │ │        │
└──────────────────┘                     └──────────────┘ └────────────┘ └────────┘
```

**Decisões principais**

| # | Decisão | Por quê |
|---|---|---|
| A1 | ✅ **Go + Gin** | O Go gera um binário único, o que deixa a imagem Docker pequena e o deploy simples |
| A2 | ✅ **PostgreSQL + GORM**, tabelas criadas por **migrações `.sql` com goose** | GORM nas consultas; as migrações em SQL deixam claro o que muda no banco e evitam surpresas do `AutoMigrate` em produção |
| A3 | ✅ **Package by feature** | Tudo de um domínio numa pasta, como o `modules/` do projeto de referência. Um iniciante em Go sempre sabe onde mexer |
| A4 | ✅ **Catálogo do MusicBrainz com cópia local sob demanda** | Gratuito e aberto. A cópia local evita o limite de 1 req/s nas leituras e mantém o perfil funcionando se o MusicBrainz cair |
| A5 | ✅ **Contrato OpenAPI gerado do código Go** (swaggo) | Repos separados precisam de um contrato explícito. As anotações ficam junto do handler e o site gera os tipos a partir do arquivo gerado |
| A6 | **Sem Redis, sem fila externa, sem worker separado no MVP** | Nada no MVP precisa disso. Rate limit, cache da busca e a fila de download das capas (uma goroutine) ficam em memória enquanto houver uma instância |
| A7 | ✅ **Docker nos dois repos; API com multi-stage build** | Imagem final só com o binário, sem compilador nem shell |

## 2. Backend (`sonora-api`)

### 2.1 Stack

| Necessidade | Pacote | Observação |
|---|---|---|
| HTTP | `github.com/gin-gonic/gin` | Roteador e middlewares. O corpo JSON é lido por `httpx.LerJSON` (64 KB, sem campo desconhecido) e validado no service, que devolve o código de cada campo em `validacao.Erros`; sem `ShouldBindJSON` nem tags `binding` |
| Banco | `gorm.io/gorm` + `gorm.io/driver/postgres` (usa `pgx` por baixo) | Consultas. **Sem `AutoMigrate`** |
| Migrações | `github.com/pressly/goose/v3` | Arquivos `.sql` em `db/migrations/`, embutidos no binário|
| Config | variáveis de ambiente → struct tipada; `godotenv` só em dev | Falha no boot se faltar alguma variável. Lista na §2.7 |
| Tokens | `github.com/golang-jwt/jwt/v5` | Access token (JWT HS256, chave em `JWT_SECRET`) |
| Rate limit | `golang.org/x/time/rate` | Um limitador por IP, em memória |
| Google | `golang.org/x/oauth2` + `github.com/coreos/go-oidc/v3` | O `go-oidc` valida o ID token (assinatura, `iss`, `aud`, `exp`) e guarda em cache as chaves públicas do Google |
| IDs | `github.com/google/uuid` (UUIDv7) ||
| Logs | `log/slog` (biblioteca padrão) | JSON em produção |
| Testes | `testing` (biblioteca padrão), só services com repositórios falsos | Exceção: as barreiras de entrada do `httpx` (como o `LerJSON`), com `httptest` |
| Contrato | `github.com/swaggo/swag` v1 + `gin-swagger` + `github.com/getkin/kin-openapi` | O swag v1 gera Swagger 2.0, mas o `openapi-typescript` do site só lê OpenAPI 3. O `cmd/openapi3` converte para `docs/swagger/openapi.json` (OpenAPI 3.0) no `make swagger`. O swag roda com `--requiredByDefault`: todo campo sai obrigatório, menos os com `omitempty` (podem não vir na resposta) e os com `validate:"optional"` (opcionais no corpo da requisição, como os de `PATCH`); campo que pode ser `null` continua obrigatório e anulável. Trocar pelo swag v2, que gera OpenAPI 3 direto, quando ele sair estável (em 2026-12 estava em `v2.0.0-rc6` e o `gin-swagger` ainda dependia do v1) |
| Lint | `golangci-lint` ||

Versões: sempre a mais recente estável no momento do scaffold (Go 1.27 já instalado).

### 2.2 Estrutura de pastas (por domínio)

```
sonora-api/
├── docs/swagger/openapi.json     # gerado por make swagger (não editar à mão); o site gera os tipos daqui
├── cmd/
│   ├── api/main.go               # sobe o servidor; subcomandos "migrate" e "health"
│   └── openapi3/main.go          # converte o Swagger 2.0 do swag em OpenAPI 3.0
├── internal/
│   ├── platform/                 # infraestrutura sem regra de negócio
│   │   ├── config/               # ambiente → struct; falha no boot se faltar algo
│   │   ├── database/             # abre o GORM, pool, transação, erros do Postgres
│   │   ├── httpx/                # middlewares (requestId, recover, cors, auth, ratelimit,
│   │   │                         #   limite de corpo, headers de segurança), envelope de erro
│   │   ├── token/                # assinar e validar o access token
│   │   ├── ator/                 # quem está chamando (UsuarioID, SessaoID), usado pelos services
│   │   ├── validacao/            # erros de validação por campo (campo → código), devolvidos pelos services
│   │   ├── musicbrainz/          # cliente HTTP: fila de 1 req/s, User-Agent, busca, release group
│   │   └── coverart/             # cliente do Cover Art Archive: id da capa frontal e download
│   ├── auth/                     # login Google, sessões, refresh, cookie, logout
│   ├── usuarios/                 # minha conta, nome de usuário, termos, top 4, exclusão, exportação
│   ├── catalogo/                 # álbuns e artistas: busca, detalhe, cópia local, re-sincronização,
│   │                             #   fila e rota das capas guardadas
│   ├── escutas/                  # registrar, editar, excluir, diário, nota atual, estatísticas
│   └── perfis/                   # leitura (só logado): /perfis/{nomeUsuario} e o diário da pessoa
├── db/migrations/                # goose: 00001_contas.sql, ... (cada feature traz as tabelas dela)
├── deploy/
│   ├── compose.yaml              # Postgres de dev (e depois o de produção)
│   └── postgres-init/            # cria sonora_owner, sonora_app e o banco no primeiro boot
├── docs/                         # estes documentos
├── .github/workflows/ci.yml      # CI de todo PR
├── Dockerfile                    # multi-stage
├── Makefile                      # make db, dev, test, lint, swagger, migrate
├── go.mod
└── .env.example
```

Cada domínio tem os mesmos arquivos:

```
internal/escutas/
├── routes.go        # registra as rotas no grupo do Gin
├── handler.go       # HTTP: lê a request, chama o service, devolve JSON. Sem regra de negócio
├── service.go       # regras + AUTORIZAÇÃO. Recebe o usuário autenticado explicitamente
├── repository.go    # acesso ao banco com GORM
├── model.go         # structs de domínio (com as tags do GORM) e erros do domínio
└── service_test.go
```

**Nomes**: arquitetura em inglês (`Handler`, `Service`, `Repository`, `ctx`, `err`, `New…`), domínio em PT-BR (`Escuta`, `Registrar`, `ErrEscutaNaoEncontrada`). Ex.: `func (s *Service) Registrar(ctx context.Context, a ator.Ator, entrada NovaEscuta) (Escuta, error)`.

**Regra de ouro:** a autorização vive no `service`, nunca só no handler. Todo método de service que lê ou muda dado de alguém recebe `a ator.Ator` logo depois do `ctx`. A exceção são os métodos `…De(usuarioID)` (e afins) que um domínio expõe para outro, como o diário e as estatísticas que o `perfis` lê de `escutas`: eles não autorizam nada e só podem ser chamados por outro service que já decidiu quem pode ver, nunca direto de um handler. O tipo `Ator` (quem está chamando: `UsuarioID`, `SessaoID`) mora em `internal/platform/ator`, para nenhum domínio precisar importar o `auth`.

**Imports entre domínios** (igual ao "imports só descem" do site):

```
auth ──▶ usuarios ──▶ escutas ──▶ catalogo ──▶ platform
            ▲            ▲
            └── perfis ──┘
```

- `platform` não importa nenhum domínio.
- `catalogo` não conhece usuário nem escuta.
- `escutas` usa `catalogo` para garantir que o álbum existe na cópia local antes de gravar.
- `usuarios` usa `escutas` na exportação de dados e `catalogo` no top 4 (pular nível para baixo pode; para cima, nunca).
- `auth` usa `usuarios` para achar ou criar a conta no login.
- `perfis` só lê: junta `usuarios` e `escutas`.
- O banco é aberto **uma vez no boot** (um pool) e injetado nos repositories; nunca abrir e fechar conexão a cada request.

### 2.3 Autenticação

Proposta (redirect, sem script do Google no site):

```
1. Site      → GET  /v1/auth/google/iniciar?voltarPara=/diario
2. API       → gera state + code_verifier (PKCE), guarda em cookie curto e assinado, redireciona para o Google
3. Google    → GET  /v1/auth/google/retorno?code=…&state=…
4. API: confere state, troca o code (com o verifier), valida o ID token (aud, iss, exp, email_verified),
        acha ou cria usuário + identidade, cria sessão, grava o refresh no cookie e redireciona:
        → https://<site>/entrar/concluido  (ou /primeiro-acesso se ainda não escolheu o nome de usuário)
5. Site      → POST /v1/auth/refresh (o navegador manda o cookie) → recebe o access token no corpo
```

- **Access token**: JWT de 15 min, só na memória da aba. Vai em `Authorization: Bearer` nas outras rotas.
- **Refresh token**: opaco, 30 dias, rotativo, guardado como hash. Cookie `sonora_rt` com `HttpOnly; Secure; SameSite=Strict; Path=/v1/auth`.
- **Reuso detectado** (refresh antigo usado de novo) → revoga a sessão inteira. Sem janela de tolerância: se a resposta de um refresh se perde na rede e o site repete com o cookie antigo, a pessoa precisa entrar de novo. Decisão consciente: mais segurança em troca de um login a mais em rede ruim.
- **Cookie do login** (`sonora_login`, passo 2): `state`, `code_verifier` e `voltarPara`, assinado com HMAC (`COOKIE_SECRET`), 10 min, `Path=/v1/auth/google`, apagado no retorno. É `SameSite=Lax`, e não `Strict`, porque a volta do Google é uma navegação vinda de outro site e um cookie `Strict` não iria junto.
- **Falha no login** (passo 4): o retorno é uma navegação do navegador, então nunca responde JSON. Pessoa cancelou no Google → `SITE_URL/entrar`. Outras falhas → `SITE_URL/entrar?erro=<codigo>` (códigos em `api-05-endpoints.md`, seção 3).
- **`Secure`** nos cookies só quando `API_URL` é `https://`: em dev, com a API em `http://localhost`, alguns navegadores descartam cookie `Secure`.
- **Várias abas**: a Web Locks API (`navigator.locks`) faz um refresh por vez; quem espera já encontra o cookie novo.
- **Requisito de domínio**: site e API no mesmo domínio registrável (ex.: `sonora.app` e `api.sonora.app`) para o cookie ser "same-site".
- **PWA no iPhone**: a PWA instalada tem cookies separados do Safari, então a pessoa entra uma vez dentro do app. O fluxo por redirect funciona em modo standalone; popup não. Testar logo no primeiro protótipo de login.

### 2.4 Catálogo (MusicBrainz + Cover Art Archive)

```
Busca:    Site ─▶ GET /v1/albuns/busca?q= ─▶ cache 24 h? ─não─▶ fila 1 req/s ─▶ MusicBrainz /ws/2/release-group?query=
                                            └─sim─▶ devolve           (nada é gravado no banco na busca)

Detalhe:  Site ─▶ GET /v1/albuns/{mbid} ─▶ existe no banco e tem < 30 dias? ─sim─▶ devolve
                                          └─não─▶ release group ─▶ edições oficiais ─▶ faixas da mais antiga
                                                  (até 3 chamadas na fila, ~3 s) ─▶ grava, devolve

Capa:     ao copiar o álbum ─▶ fila de capas (uma por vez, em segundo plano) ─▶ Cover Art Archive front-250 e front-500
                                ─▶ volume /dados/capas/{mbid}/ ─▶ servida em GET /v1/albuns/{mbid}/capa/{250|500} (logado)
          ressincronização (30 dias) ─▶ confere o id da imagem no redirecionamento do front-250 ─▶ baixa de novo só se mudou
          busca (álbum não copiado) ─▶ <img> direto do Cover Art Archive
```

- **`User-Agent`** obrigatório pelo MusicBrainz: `Sonora/<versão> ( <contato> )`. Sem ele, a API deles bloqueia.
- **Fila global**: um único `rate.Limiter` (`golang.org/x/time/rate`) de 1 por segundo na frente de todas as chamadas, para nunca passar do limite. Uma chamada espera a vez no máximo 10 s e tem timeout de 5 s depois que sai da fila. O limite do MusicBrainz é global (todos os clientes deles juntos) e, quando enche, ele responde `503` mesmo para quem respeita 1 req/s; por isso, `5xx` e falha de rede são tentados até mais 2 vezes, cada vez esperando a vez na fila. Fila estourada, tempo esgotado, tentativas esgotadas ou qualquer resposta que não seja 200 ou 404 contam como MusicBrainz indisponível (e ficam no log como aviso).
- **Faixas**: vêm da edição oficial mais antiga do release group (edição sem data vai para o fim). Sem edição oficial, o álbum fica sem faixas.
- **Só álbum e EP**: a busca filtra por tipo primário; um release group de outro tipo responde `404 albumNaoEncontrado` no detalhe (se já houver cópia, ela continua valendo).
- **MusicBrainz fora**: a busca devolve `503 catalogoIndisponivel`; detalhe de álbum já copiado continua funcionando com a cópia, mesmo velha. O mesmo vale se o MusicBrainz passar a dizer que o MBID não existe.
- **Cache da busca**: em memória, por texto (sem diferenciar maiúsculas) e página, por 24 h, com no máximo 1000 buscas guardadas.
- **Registrar escuta** de um álbum ainda não copiado copia antes de gravar (mesmo caminho do detalhe).
- **Capas**: guardadas no volume da API, fora do banco. Com o Cover Art Archive fora, só a busca fica sem capa; o resto usa as guardadas. A rota da capa exige login, e o site baixa a imagem com o token (`blob`).

### 2.5 API — convenções

- Base `/v1`, JSON em `camelCase` PT-BR (`nomeExibicao`, `ouvidaEm`), datas em RFC 3339 UTC; datas sem hora (`ouvidaEm`) em `AAAA-MM-DD`.
- Paginação por cursor (`?cursor=&limite=`) nas listas que crescem.
- Erros no envelope do projeto de referência: `{ "erro": { "codigo", "mensagem", "campos" } }` (códigos no doc api-05).
- `X-Request-Id` em toda resposta.
- CORS com lista fixa.
- Headers de segurança: `X-Content-Type-Options: nosniff` em toda resposta; `Cache-Control: no-store` em toda resposta do `/v1`, inclusive preflight e 404 (a rota da capa troca por `private, max-age=31536000`); `Strict-Transport-Security: max-age=31536000` só em produção (em dev a API roda em `http://localhost`).

- `GET /healthz` e `GET /readyz` ficam **fora do `/v1`**, em inglês e fora do Swagger: quem chama é a infraestrutura (Docker, monitor), não o site, e a resposta não muda com a versão da API.
- Swagger só em dev (`APP_ENV=dev`): a interface em `/swagger/index.html` e o contrato em `/openapi.json`. Em produção as duas rotas não existem; o site lê o `docs/swagger/openapi.json` do repo.

### 2.6 Docker (multi-stage)

Rascunho do `Dockerfile` da API, para referência (o arquivo de verdade nasce no scaffold):

```dockerfile
# 1) Compila. Imagem grande, com o Go inteiro, que é jogada fora no final.
FROM golang:1.27-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/api ./cmd/api
RUN mkdir -p /out/dados/capas

# 2) Roda. Só o binário, a pasta das capas, certificados CA e fusos; sem shell, sem root.
FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/api /api
COPY --from=build --chown=65532:65532 /out/dados /dados
ENV CAPAS_DIR=/dados/capas
EXPOSE 8080
HEALTHCHECK --interval=30s --timeout=5s --start-period=10s --retries=3 CMD ["/api", "health"]
ENTRYPOINT ["/api"]
```

- `CGO_ENABLED=0` gera um binário estático (não depende de bibliotecas do sistema), por isso roda numa imagem sem nada.
- As migrações vão **dentro do binário** (`embed`), então a imagem final não precisa de arquivos extras.
- A pasta das capas é criada no estágio de build (a imagem final não tem shell para um `mkdir`) e copiada com o dono `65532`, o usuário `nonroot`, para a API poder gravar. O volume das capas é montado em `/dados/capas`.
- Sem shell nem `curl` na imagem, o `HEALTHCHECK` usa o subcomando `api health`, que chama `/healthz` no localhost e sai com 0 ou 1.
- Tamanho medido no scaffold: ~54 MB descompactada (a estimativa inicial era 15–25 MB). A interface do Swagger embutida pelo `gin-swagger` entra no binário mesmo sem ser servida em produção.

### 2.7 Variáveis de ambiente

| Variável | Obrigatória | Para quê |
|---|---|---|
| `APP_ENV` | sim | `dev` ou `prod`. Em `dev` lê o `.env`, loga em texto e serve o Swagger; em `prod` loga em JSON |
| `PORT` | não (8080) | Porta HTTP |
| `DATABASE_URL` | sim, no servidor | Conexão como `sonora_app` (sem DDL) |
| `MIGRATIONS_DATABASE_URL` | sim, no `api migrate` | Conexão como `sonora_owner`. O servidor nunca lê essa variável, então o container da API em produção não precisa da senha de quem tem DDL |
| `API_URL` | sim, no servidor | Origem da API, sem barra no final (`http://localhost:8080`). Monta a URL de retorno do Google (`API_URL/v1/auth/google/retorno`) e decide o `Secure` dos cookies |
| `SITE_URL` | sim, no servidor | Origem do site, sem barra no final (`http://localhost:5173`). Destino dos redirects do login e a única origem liberada no CORS e na checagem de `Origin` |
| `GOOGLE_CLIENT_ID`, `GOOGLE_CLIENT_SECRET` | sim, no servidor | Cliente OAuth "Aplicativo da Web" do Google Cloud, com `API_URL/v1/auth/google/retorno` entre os URIs de redirecionamento autorizados |
| `JWT_SECRET` | sim, no servidor | Assina o access token. Mínimo de 32 caracteres (`openssl rand -base64 32`) |
| `MUSICBRAINZ_CONTATO` | sim, no servidor | Contato (e-mail ou URL) que vai no `User-Agent` das chamadas ao MusicBrainz, exigido pelas regras de uso deles. O mesmo `User-Agent` vai nas chamadas ao Cover Art Archive |
| `CAPAS_DIR` | sim, no servidor | Pasta das capas guardadas (`./dados/capas` em dev, ignorada pelo git). A imagem do container já define `/dados/capas`, onde vai o volume. A API cria a pasta ao subir se ela não existir |
| `COOKIE_SECRET` | sim, no servidor | Assina o cookie do login. Separada da `JWT_SECRET` para uma não servir para forjar o outro. Mínimo de 32 caracteres |

`.env.example` tem os valores de dev, incluindo as senhas do Postgres de `deploy/compose.yaml`.

## 3. Site (`sonora-web`)

O plano do site (stack, estrutura, PWA e Docker) fica no próprio repo: `sonora-web/docs/web-01-arquitetura.md`.

## 4. Infra e entrega

- **Dev**: `docker compose` só com o Postgres; API com `air` (recompila ao salvar); site com `pnpm dev`.
- **Ambientes**: `dev` (sua máquina) e `prod`. Staging só se precisar.
- **Hospedagem**: **NAS + Cloudflare Tunnel**: dois containers (API e site) + Postgres, HTTPS pelo Cloudflare, backup diário do banco. A API tem um volume para as capas, fora do backup porque elas podem ser baixadas de novo.
- **Git**: GitHub, `main` + branch por issue (`<nº da issue>/<descricao-kebab>`) + PR. CI (`.github/workflows/ci.yml`, GitHub Actions) em todo PR para a `main` e em push na `main`: gofmt, `go vet`, `go mod tidy -diff`, `make lint`, testes com `-race`, contrato em dia (`make swagger` sem diferença no `openapi.json`) e build da imagem Docker, sem publicar. As actions ficam fixadas pelo SHA do commit.

## 5. Segurança — resumo por camada

| Camada | Medidas |
|---|---|
| Site | Access token só em memória, CSP, nada de `dangerouslySetInnerHTML`, textos de usuário sempre como texto |
| Transporte | HTTPS em tudo, HSTS |
| API | Autorização no service, validação e limite de corpo, rate limit, CORS fixo, erro sem detalhe interno, logs sem dado pessoal |
| Sessão | Refresh com hash, rotação e detecção de reuso; cookie `HttpOnly; Secure; SameSite=Strict` restrito a `/v1/auth` |
| Banco | Usuário da aplicação sem DDL, migrações com outro usuário, backup diário |
| Container | Imagem distroless sem shell, usuário sem privilégio, segredos só por ambiente |
| Terceiros | MusicBrainz com fila e timeout; MusicBrainz fora não derruba o resto |
