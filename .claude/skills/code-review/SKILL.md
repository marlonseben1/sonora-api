---
name: code-review
description: Revisa código da sonora-api (Go, Gin, GORM, goose, Postgres) antes do merge: checklist de Go, autorização, banco, segurança, contrato com o site, severidade e formato do relatório. Use ao revisar branch, PR ou diff.
---

# Code review: sonora-api

API em Go do diário de álbuns Sonora. A revisão é **somente leitura**: não edite arquivos nem rode
comandos que alterem o repositório; o resultado é um relatório, nunca correções aplicadas.
Oportunidades de limpeza estrutural fora do escopo da mudança: aponte como Ponto de atenção
seguindo a skill `tidying`, sem aplicar.

## Contexto técnico

- Go 1.27, Gin, GORM, goose (migrações `.sql` embutidas), PostgreSQL 18
- Package by feature: `internal/<dominio>/` com `routes`, `handler`, `service`, `repository`, `model`
- Arquitetura em `docs/api-03-arquitetura.md`; contrato em `docs/api-05-endpoints.md`;
  banco em `docs/api-04-banco-de-dados.md`

## Como revisar

1. Entenda o objetivo (issue e PR) antes de ler linha por linha.
2. Liste os arquivos alterados e a camada de cada um.
3. Procure o que deveria ter mudado junto e não mudou: migração, índice, anotação do swaggo, código
   de erro no doc api-05, teste do service.
4. Confira se reaproveita o que já existe (helpers de `platform/`, erros, consultas).
5. Confira a aderência às decisões numeradas. Mudança de decisão sem confirmação do dono é Alto.

## Checklist

### Go

- Erro ignorado (`_ =`), erro sem contexto, `panic` fora do boot
- `ctx` da requisição repassado até o banco e as chamadas HTTP
- Goroutine sem fim definido ou sem tratar erro; dado compartilhado sem sincronização
- Interface criada sem necessidade, ou declarada longe de quem usa
- `defer` dentro de laço; recurso não fechado (`resp.Body`)

### Camadas e autorização

- Regra de negócio ou autorização no handler em vez do service
- Recurso de outra pessoa acessível, ou respondendo diferente de "não existe"
- Rota `logado` sem exigir primeiro acesso e termos (exceto as de `/v1/minha-conta` previstas)
- Import que quebra a direção `auth → usuarios → escutas → catalogo → platform`

### Banco

- Migração alterada depois de aplicada (deve ser uma nova)
- Escrita em várias tabelas sem transação
- Consulta sem índice para o caso principal, N+1, `SELECT *` em lista grande
- `CHECK`/`NOT NULL`/`UNIQUE` do doc api-04 faltando na migração
- `AutoMigrate` ou soft delete do GORM (proibidos)

### Contrato e erros

- Envelope de erro fora do padrão; `codigo` novo que não está no doc api-05
- Mensagem interna (Go, GORM, Postgres) vazando para o cliente
- Campo novo na resposta sem anotação do swaggo atualizada
- JSON aceitando campo desconhecido

### Segurança e privacidade

- E-mail, token ou dado pessoal em log ou em resposta sobre outra pessoa
- Segredo no código ou em arquivo versionado
- Cookie de refresh sem `HttpOnly; Secure; SameSite=Strict; Path=/v1/auth`
- `voltarPara` aceitando URL absoluta (open redirect)
- Rate limit faltando em login, busca ou escrita

### MusicBrainz

- Chamada fora da fila global de 1 req/s ou sem `User-Agent`
- Busca gravando no banco (só o detalhe e o registro copiam o álbum)

## Severidade

| Severidade | Critério | Ação |
|---|---|---|
| Blocker | Falha de autorização, vazamento de dado pessoal, perda de dados, crash em fluxo principal | Bloquear merge |
| Alto | Migração errada, contrato quebrado com o site, decisão alterada sem confirmação | Bloquear merge |
| Médio | Edge case raro, erro mal classificado, falta de teste em regra nova | Aprovar com ressalva |
| Baixo | Nome, comentário, texto | Registrar para depois |

## Formato obrigatório da resposta

**Resultado da revisão:** APROVADO / APROVADO COM RESSALVAS / NECESSITA CORREÇÕES

**Problemas encontrados** (um por item): severidade; arquivo e função; problema; por que é um
problema; como corrigir.

**Pontos de atenção** (não bloqueantes)

**O que está correto** (breve)

**Cenários para testar manualmente**

**Resumo** (2 a 3 frases)
