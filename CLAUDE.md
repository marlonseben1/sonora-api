# CLAUDE.md

Este arquivo orienta o Claude Code ao trabalhar neste repositório.

## O que é este projeto

API da **Sonora**, um diário de álbuns ("Letterboxd de álbuns"): a pessoa entra com Google,
registra os álbuns que escutou com nota de meia em meia estrela e comentário, monta um top 4 e vê
tudo num diário. Perfis são vistos só por quem está logado. O site React (PWA) fica no repositório
separado `sonora-web`; um app Flutter vem depois.

Estado: scaffold, **login com Google + sessão**, **primeiro acesso**, **editar perfil**, **top 4**, **catálogo** (busca e detalhe de álbum pelo MusicBrainz), **escutas** (registrar, editar, excluir, diário e minhas escutas do álbum), **perfis** (perfil público com estatísticas e o diário da pessoa), **exclusão de conta e exportação de dados** (com a rotina de limpeza numa goroutine) e **capas guardadas** (fila de download do Cover Art Archive numa goroutine, servidas pela API) implementados (`internal/auth`, `internal/usuarios`, `internal/catalogo`, `internal/escutas`, `internal/perfis`). O planejamento está em `docs/`.

## Documentação (leia antes de mexer)

| Doc                                 | Para quê                                                                             |
| ----------------------------------- | ------------------------------------------------------------------------------------ |
| `docs/api-01-visao-produto.md`      | Conceito, glossário, escopo do MVP                                                   |
| `docs/api-02-requisitos.md`         | Requisitos com IDs estáveis (`RF-ESC-01`, `RNF-SEC-02`)                              |
| `docs/api-03-arquitetura.md`        | Arquitetura, stack, estrutura de pastas, convenções da API                           |
| `docs/api-04-banco-de-dados.md`     | Tabelas, índices, consultas, migrações                                               |
| `docs/api-05-endpoints.md`          | Rotas, objetos, códigos de erro, rate limit, checklist de autorização                |

Docs do site no `sonora-web/docs/`: `web-01-arquitetura.md`, `web-02-telas.md` (telas e estados),
`web-03-design-system.md`, `web-04-requisitos.md` (requisitos só de tela), `prototipo/index.html`
(protótipo navegável).

Decisão nova ou mudada: atualize os docs afetados no mesmo PR, no repo a que ela pertence.

## Nada é assumido

Qualquer escolha de produto ou técnica que não esteja nos docs vira
**pergunta**, com opções e uma recomendação, antes de implementar.

## Subagents

- **backend**: implementa em Go (handlers, services, repositories, migrações, testes de service).
- **cto**: decisões de arquitetura, dependências novas, padrões novos, mudanças no contrato com o
  site. Consulte antes de introduzir dependência ou padrão novo. Não modifica arquivos.

Nenhum subagent pode commitar, dar push, resetar ou mergear. Podem criar branch.

## Arquitetura em uma tela

```
cmd/api/main.go                 servidor e subcomandos "migrate" e "health"
cmd/openapi3/                   converte o Swagger 2.0 do swag em OpenAPI 3.0
internal/platform/              config, database, httpx, token, ator, validacao, musicbrainz, coverart (sem regra de negócio)
internal/<dominio>/             routes → handler → service → repository → model
db/migrations/                  goose (.sql embutido no binário)
docs/swagger/openapi.json       contrato gerado por make swagger (não editar à mão)
```

Imports entre domínios só nesta direção: `auth → usuarios → escutas → catalogo → platform`;
`perfis → usuarios, escutas`. Autorização **sempre no service**. Detalhes no agente `backend` e em
`docs/api-03-arquitetura.md`.

## Comandos

Primeira vez: `cp .env.example .env` e preencha (em dev, `APP_ENV=dev` e URLs `postgres://<usuário>:<senha>@localhost:5432/sonora?sslmode=disable`), depois `make db` e `make migrate`. Para entrar com Google em dev, crie um cliente OAuth "Aplicativo da Web" no Google Cloud com `http://localhost:8080/v1/auth/google/retorno` como URI de redirecionamento.

| Comando        | O que faz                                                                     |
| -------------- | ----------------------------------------------------------------------------- |
| `make db`      | Sobe o Postgres de dev (`deploy/compose.yaml`); `make db-down` para           |
| `make dev`     | API com `air`, recompilando ao salvar (`http://localhost:8080`)               |
| `make migrate` | `api migrate up` como `sonora_owner` (também há `down` e `status`)            |
| `make swagger` | Gera `docs/swagger/openapi.json`. Rode depois de mudar anotações de handler   |
| `make test`    | `go test ./...`                                                               |
| `make lint`    | `golangci-lint` (versão fixa no `Makefile`, roda via `go run`)                |
| `make build`   | Binário em `bin/api`                                                          |

Em dev: Swagger em `http://localhost:8080/swagger/index.html`; saúde em `/healthz` e `/readyz`.

## Sem abstração especulativa

- Função, arquivo, tipo ou interface para **um chamador só** fica inline no chamador.
- Parâmetro ou opção que nenhum chamador usa não entra.
- Interface só quando há duas implementações reais (ou o falso do teste de service).

## Comentários

Comentário é bem-vindo quando explica algo que o código sozinho não deixa claro (principalmente o
porquê). O código e os comentários são a própria documentação: **nunca** citam os docs (`docs/api-0x`,
seções), IDs de requisito (`RF-…`, `RNF-…`) nem ADRs. Se a regra importa para entender o código,
explique-a no comentário.

## Git: issue, branch, commit e pull request

Antes de criar issue, branch, commit ou PR, leia `.claude/context/fluxo-git.md`. Resumo:

1. Toda mudança começa com uma issue no GitHub
2. Branch `<nº da issue>/<descricao-kebab>` a partir da `main` atualizada
3. Commit `tipo(escopo): :emoji: descrição (#nº da issue)`
4. PR para a `main` com `gh`, **sem nunca mergear** (só o dono mergeia)

**Nunca commitar o `.env`** (nem qualquer arquivo com senha ou token).

Mensagens de commit, PR e issue **sem** `Co-Authored-By`, `Generated with Claude Code` ou qualquer
assinatura de IA, mesmo que a ferramenta peça.

## Idioma

Conversa, docs e commits em português (PT-BR). No código: domínio em português, termos técnicos em
inglês.
