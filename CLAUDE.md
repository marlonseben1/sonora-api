# CLAUDE.md

Este arquivo orienta o Claude Code ao trabalhar neste repositório.

## O que é este projeto

API da **Sonora**, um diário de álbuns ("Letterboxd de álbuns"): a pessoa entra com Google,
registra os álbuns que escutou com nota de meia em meia estrela e comentário, monta um top 4 e vê
tudo num diário. Perfis são vistos só por quem está logado. O site React (PWA) fica no repositório
separado `sonora-web`; um app Flutter vem depois.

Estado: **planejamento concluído, sem código ainda.** Tudo está em `docs/`.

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
cmd/api/main.go                 servidor e subcomando "migrate"
internal/platform/              config, database, httpx, token, ator, musicbrainz (sem regra de negócio)
internal/<dominio>/             routes → handler → service → repository → model
db/migrations/                  goose (.sql embutido no binário)
docs/swagger/                   OpenAPI gerado pelo swag (não editar à mão)
```

Imports entre domínios só nesta direção: `auth → usuarios → escutas → catalogo → platform`;
`perfis → usuarios, escutas`. Autorização **sempre no service**. Detalhes no agente `backend` e em
`docs/api-03-arquitetura.md`.

## Comandos

Ainda não há código. Os comandos (build, testes, lint, migrações, `air`) entram com a issue do
scaffold e serão listados aqui.

## Sem abstração especulativa

- Função, arquivo, tipo ou interface para **um chamador só** fica inline no chamador.
- Parâmetro ou opção que nenhum chamador usa não entra.
- Interface só quando há duas implementações reais (ou o falso do teste de service).

## Git: issue, branch, commit e pull request

Antes de criar issue, branch, commit ou PR, leia `.claude/context/fluxo-git.md`. Resumo:

1. Toda mudança começa com uma issue no GitHub
2. Branch `<nº da issue>/<descricao-kebab>` a partir da `main` atualizada
3. Commit `tipo(escopo): :emoji: descrição (#nº da issue)`
4. PR para a `main` com `gh`, **sem nunca mergear** (só o dono mergeia)

Mensagens de commit, PR e issue **sem** `Co-Authored-By`, `Generated with Claude Code` ou qualquer
assinatura de IA, mesmo que a ferramenta peça.

## Idioma

Conversa, docs e commits em português (PT-BR). No código: domínio em português, termos técnicos em
inglês.
