# Sonora — Banco de dados (MVP)

> Rascunho v0.2 (2026-12-15). PostgreSQL, versão 18. Tabelas criadas por **migrações `.sql` com goose** e lidas/escritas pelo **GORM**. Cada feature cria as tabelas dela numa migração própria: `00001_contas.sql` traz as de conta e login (3.1), `00002_catalogo.sql` as do catálogo (3.2), `00003_escutas.sql` a de escutas e `00004_favoritos.sql` a do top 4 (3.3).

## 1. Convenções

- Nomes de tabela e coluna em **PT-BR, snake_case, sem acento**, tabelas no plural (`escutas`, `albuns`).
- Chave primária `id uuid` com **UUIDv7** (`DEFAULT uuidv7()` no Postgres 18; o Go também pode gerar).
- Datas e horas em `timestamptz` (sempre UTC); data sem hora em `date` (`ouvida_em`).
- `criado_em` e `atualizado_em` em toda tabela que muda; `atualizado_em` é atualizado pela aplicação.
- **Sem soft delete.** Excluir é excluir (LGPD). Por isso **não** usamos o `gorm.Model` (que traz `DeletedAt` e IDs inteiros).
- Regras simples ficam também no banco (`CHECK`, `UNIQUE`, `NOT NULL`, chaves estrangeiras), como segunda linha de defesa depois do service.
- O GORM **nunca** cria nem altera tabela (`AutoMigrate` proibido). Cada struct declara `TableName()` e as tags de coluna.

## 2. Mapa das tabelas

```
usuarios ─┬─< identidades           (login Google: provedor + sub)
          ├─< sessoes ──< tokens_refresh
          ├─< aceites_termos
          ├─< escutas >── albuns ─┬─< albuns_artistas >── artistas
          └─< favoritos >─┘       │
                                  └─ faixas em JSONB dentro de albuns
```

MVP: **10 tabelas**, além da `goose_db_version` do goose.

## 3. Tabelas, uma por uma

### 3.1 Conta e login

**`usuarios`**

| Coluna | Tipo | Regra |
|---|---|---|
| `id` | `uuid` PK | UUIDv7 |
| `email` | `text` NOT NULL | Vem do Google; nunca aparece para outras pessoas (RNF-PRIV-02) |
| `nome_exibicao` | `text` NOT NULL | 1 a 30 caracteres |
| `nome_usuario` | `text` NULL, UNIQUE | `NULL` até o primeiro acesso. Minúsculo, `^[a-z][a-z0-9_.]{2,19}$` |
| `nome_usuario_definido_em` | `timestamptz` NULL | Quando o nome de usuário foi escolhido pela última vez, **incluindo o primeiro acesso**. A próxima troca só a partir de `+ 30 dias` |
| `bio` | `text` NOT NULL DEFAULT `''` | Até 160 caracteres |
| `exclusao_agendada_em` | `timestamptz` NULL | Preenchido ao pedir exclusão |
| `criado_em`, `atualizado_em` | `timestamptz` NOT NULL | |

**`identidades`** — como a pessoa entra. Separada de `usuarios` para outro provedor entrar depois sem mudar a tabela de usuários.

| Coluna | Tipo | Regra |
|---|---|---|
| `id` | `uuid` PK | |
| `usuario_id` | `uuid` FK → `usuarios` ON DELETE CASCADE | |
| `provedor` | `text` NOT NULL | `CHECK (provedor IN ('google'))` |
| `sub` | `text` NOT NULL | ID estável do Google. **Nunca** identificar a pessoa pelo e-mail |
| `email` | `text` NOT NULL | E-mail no provedor no último login |
| `criado_em` | `timestamptz` NOT NULL | |
| | | `UNIQUE (provedor, sub)` |

**`sessoes`** — um dispositivo logado.

| Coluna | Tipo | Regra |
|---|---|---|
| `id` | `uuid` PK | Vai no access token (`sid`) |
| `usuario_id` | `uuid` FK ON DELETE CASCADE | |
| `user_agent` | `text` NOT NULL DEFAULT `''` | Cortado em 200 caracteres; para "sessões ativas" (v2) |
| `criado_em`, `ultimo_uso_em` | `timestamptz` NOT NULL | |
| `expira_em` | `timestamptz` NOT NULL | 30 dias, renovado a cada refresh |
| `revogada_em` | `timestamptz` NULL | Logout, "sair de todos" ou reuso detectado |
| `motivo_revogacao` | `text` NULL | `logout`, `sair_de_todos`, `reuso_detectado`, `exclusao` |

**`tokens_refresh`** — cada refresh emitido. Guardar os usados permite detectar reuso.

| Coluna | Tipo | Regra |
|---|---|---|
| `id` | `uuid` PK | |
| `sessao_id` | `uuid` FK → `sessoes` ON DELETE CASCADE | |
| `hash` | `bytea` NOT NULL UNIQUE | SHA-256 do token. **O token em si nunca é gravado** |
| `criado_em` | `timestamptz` NOT NULL | |
| `usado_em` | `timestamptz` NULL | Preenchido na rotação. Token com `usado_em` apresentado de novo → revoga a sessão |

**`aceites_termos`**

| Coluna | Tipo | Regra |
|---|---|---|
| `usuario_id` | `uuid` FK ON DELETE CASCADE | |
| `documento` | `text` | `CHECK (documento IN ('termos', 'privacidade'))` |
| `versao` | `text` | Ex.: `2026-12-15` |
| `aceito_em` | `timestamptz` NOT NULL | |
| | | PK `(usuario_id, documento, versao)` |

### 3.2 Catálogo (cópia do MusicBrainz)

**`artistas`**

| Coluna | Tipo | Regra |
|---|---|---|
| `id` | `uuid` PK | |
| `mbid` | `uuid` NOT NULL UNIQUE | ID do artista no MusicBrainz |
| `nome` | `text` NOT NULL | |
| `nome_ordenacao` | `text` NOT NULL | "Beatles, The" (vem do MusicBrainz) |
| `criado_em`, `atualizado_em` | `timestamptz` NOT NULL | |

**`albuns`** — um *release group*.

| Coluna | Tipo | Regra |
|---|---|---|
| `id` | `uuid` PK | Usado só dentro do banco (FKs) |
| `mbid` | `uuid` NOT NULL UNIQUE | ID do release group; é o que a API expõe |
| `titulo` | `text` NOT NULL | |
| `credito` | `text` NOT NULL | Texto pronto do crédito ("Milton Nascimento & Lô Borges"), para não montar a cada leitura |
| `tipo_primario` | `text` NULL | `Album` ou `EP` (só esses entram na busca) |
| `tipos_secundarios` | `text[]` NOT NULL DEFAULT `'{}'` | `Live`, `Compilation`, `Soundtrack`… |
| `data_lancamento` | `text` NULL | Como vem do MusicBrainz: `AAAA`, `AAAA-MM` ou `AAAA-MM-DD` |
| `ano` | `smallint` NULL | Extraído de `data_lancamento`, para ordenar e exibir |
| `release_mbid` | `uuid` NULL | Release de onde vieram as faixas |
| `faixas` | `jsonb` NOT NULL DEFAULT `'[]'` | `[{ "disco": 1, "posicao": 1, "titulo": "…", "duracaoMs": 215000 }]`. Em JSONB porque faixa não tem escuta nem relação própria |
| `tem_capa` | `boolean` NULL | Se o Cover Art Archive tem capa frontal (`NULL` = não verificado) |
| `capa_id` | `text` NULL | Id da imagem no Cover Art Archive (vem no endereço para onde o `front-250` redireciona). Na ressincronização, só baixa a capa de novo se o id mudou |
| `capa_versao` | `timestamptz` NULL | Quando a capa guardada mudou pela última vez; vira o `?v=` da URL. `NULL` = ainda não guardada |
| `sincronizado_em` | `timestamptz` NOT NULL | Última cópia do MusicBrainz; re-sincroniza com mais de 30 dias |
| `criado_em` | `timestamptz` NOT NULL | |

Capas: **as imagens não ficam no banco.** Ao copiar o álbum, a API baixa a capa de 250 e de 500 px do Cover Art Archive para um volume do container (`/dados/capas/{mbid}/`) e a serve em `/v1/albuns/{mbid}/capa/{250|500}`, só para quem está logado. O banco guarda só `tem_capa`, `capa_id` e `capa_versao`. Na ressincronização de 30 dias, a API confere o id da imagem e só baixa de novo se ele mudou. Na exclusão de conta as capas ficam, como os álbuns.

A fila de capas é uma goroutine que atende um álbum por vez (o mesmo `User-Agent` do MusicBrainz, com o contato). Entram nela o álbum recém-copiado e o ressincronizado. A rotina de hora em hora (seção 7) põe de volta os álbuns com `tem_capa` `NULL` (download que falhou, ou álbum copiado antes das capas existirem) e os que têm capa guardada mas perderam os arquivos (o volume fica fora do backup). Sem capa no acervo: `tem_capa = false` e os arquivos somem. Quando o MusicBrainz mescla o álbum e a cópia troca de `mbid`, a capa volta a "não verificada" e a pasta do `mbid` antigo é apagada.

**`albuns_artistas`** — crédito do álbum (pode ter mais de um artista).

| Coluna | Tipo | Regra |
|---|---|---|
| `album_id` | `uuid` FK → `albuns` ON DELETE CASCADE | |
| `posicao` | `smallint` | Ordem no crédito |
| `artista_id` | `uuid` FK → `artistas` | |
| `nome_creditado` | `text` NOT NULL | Como aparece neste álbum |
| `juncao` | `text` NOT NULL DEFAULT `''` | " & ", " feat. " |
| | | PK `(album_id, posicao)` |

### 3.3 Escutas e top 4

**`escutas`**

| Coluna | Tipo | Regra |
|---|---|---|
| `id` | `uuid` PK | UUIDv7 (ordem de criação, usado no cursor) |
| `usuario_id` | `uuid` FK ON DELETE CASCADE | |
| `album_id` | `uuid` FK → `albuns` ON DELETE RESTRICT | |
| `ouvida_em` | `date` NOT NULL | A partir de 1900-01-01 e nunca no futuro, conferido no service. Sem o fuso do aparelho, "hoje" é o do fuso mais adiantado (UTC+14) |
| `nota` | `smallint` NOT NULL | `CHECK (nota BETWEEN 1 AND 10)`: 1 = ½ estrela, 10 = 5 estrelas |
| `comentario` | `text` NULL | Até 500 caracteres; `CHECK (char_length(comentario) <= 500)` |
| `criado_em`, `atualizado_em` | `timestamptz` NOT NULL | |

Várias escutas do mesmo álbum pela mesma pessoa são permitidas: **não** existe `UNIQUE (usuario_id, album_id)`.

**`favoritos`** — o top 4.

| Coluna | Tipo | Regra |
|---|---|---|
| `usuario_id` | `uuid` FK ON DELETE CASCADE | |
| `posicao` | `smallint` | `CHECK (posicao BETWEEN 1 AND 4)` |
| `album_id` | `uuid` FK → `albuns` ON DELETE RESTRICT | |
| | | PK `(usuario_id, posicao)`, `UNIQUE (usuario_id, album_id)` |

Salvar o top 4 substitui a lista inteira numa transação (apaga as linhas do usuário e insere as novas), o que evita a dança de trocar posições com `UNIQUE`. A transação começa com `SELECT … FROM usuarios … FOR NO KEY UPDATE` na conta: dois saves ao mesmo tempo rodam um depois do outro, senão o segundo não veria as linhas inseridas pelo primeiro e esbarraria na chave primária.

## 4. Índices que importam

| Índice | Para quê |
|---|---|
| `escutas (usuario_id, ouvida_em DESC, id DESC)` | Diário com cursor e escutas recentes do perfil |
| `escutas (usuario_id, album_id, ouvida_em DESC, id DESC)` | "Minhas escutas" no álbum e nota atual |
| `usuarios (nome_usuario)` UNIQUE | Abrir perfil por `/@usuario` e disponibilidade do nome |
| `identidades (provedor, sub)` UNIQUE | Login |
| `tokens_refresh (hash)` UNIQUE | Refresh |
| `tokens_refresh (sessao_id)` | Apagar sessão sem varrer a tabela no `ON DELETE CASCADE` |
| `sessoes (usuario_id) WHERE revogada_em IS NULL` | "Sair de todos" |
| `albuns (mbid)` / `artistas (mbid)` UNIQUE | Achar a cópia local |

## 5. Consultas principais

**Diário (cursor):** ordem `ouvida_em DESC, id DESC`. O cursor é `(ouvida_em, id)` da última linha, codificado em base64. Próxima página: `WHERE usuario_id = ? AND (ouvida_em, id) < (?, ?) ORDER BY ouvida_em DESC, id DESC LIMIT ?`.

**Nota atual de um álbum:**

```sql
SELECT nota FROM escutas
WHERE usuario_id = $1 AND album_id = $2
ORDER BY ouvida_em DESC, id DESC
LIMIT 1;
```

**Estatísticas do perfil** (calculadas na hora; com o índice acima é barato no MVP):

```sql
SELECT nota, count(*) AS quantidade
FROM escutas WHERE usuario_id = $1
GROUP BY nota;
```

O service monta a distribuição (10 posições, de ½ a 5 estrelas), o total e a média em estrelas com uma casa a partir dessas contagens.

Se ficar caro com o crescimento, vira uma tabela de contadores atualizada no registro (não no MVP).

## 6. MBID mesclado no MusicBrainz

Quando dois release groups são mesclados no MusicBrainz, o MBID antigo passa a devolver o novo. Na re-sincronização:
- Se o MBID novo **não** existe no nosso banco: atualiza `albuns.mbid` para o novo.
- Se o MBID novo **já** existe: numa transação, aponta as `escutas` e `favoritos` do álbum antigo para o novo (resolvendo duplicata no top 4) e apaga o antigo. **Ainda não implementado** (issue #10): por enquanto as duas linhas ficam, e o detalhe pelo MBID antigo responde com o álbum do MBID novo. Escutas registradas depois disso vão para a cópia nova, e as antigas continuam na antiga.

## 7. Exclusão de conta (LGPD)

1. Pedido de exclusão: grava `exclusao_agendada_em = now() + 7 dias`, revoga todas as sessões, o perfil some (`404` para os outros).
2. Entrar de novo dentro dos 7 dias limpa `exclusao_agendada_em` (cancela).
3. A rotina de limpeza apaga `usuarios` vencidos. O `ON DELETE CASCADE` leva identidades, sessões, tokens, aceites, escutas e favoritos. Álbuns e artistas ficam (não são dado pessoal).

Sem worker no MVP (A6): a rotina é uma goroutine com `time.Ticker` dentro da API (funciona com uma instância), que roda ao subir e de hora em hora, então a conta some no máximo uma hora depois da carência. A mesma rotina apaga as sessões expiradas há mais de 30 dias (o `CASCADE` leva os refresh delas) e põe de volta na fila as capas pendentes (seção 3.2).

Entre o pedido e o fim da carência, a conta conta como inexistente para tudo o que a lê pelo id (o access token que sobrou dá `401`). Só o login, que acha a conta pela identidade do Google, a enxerga, e é ele que cancela a exclusão.

## 8. Usuários do banco (privilégio mínimo; RNF-SEC-08)

| Usuário | Pode | Usado por |
|---|---|---|
| `sonora_owner` | Dono do schema: DDL | Só `api migrate` |
| `sonora_app` | `SELECT, INSERT, UPDATE, DELETE` nas tabelas, `USAGE` no schema. **Sem DDL** | A API rodando |

Criados por um script de init do container do Postgres (dev) e por SQL manual em produção. `ALTER DEFAULT PRIVILEGES` garante que tabelas novas já nasçam com a permissão do `sonora_app`.

## 9. Migrações

- `db/migrations/NNNNN_descricao.sql` com `-- +goose Up` e `-- +goose Down`.
- **Nunca editar uma migração já aplicada** em qualquer ambiente; corrigir com uma nova (RNF-OPS-04).
- Embutidas no binário com `embed` e executadas por `api migrate up`.
- Uma migração por feature, com as tabelas, índices e `CHECK`s dela. A primeira, `00001_contas.sql`, traz as tabelas de conta e login (3.1) e também as permissões do `sonora_app` (`GRANT USAGE` no schema e `ALTER DEFAULT PRIVILEGES`), que valem para as tabelas das migrações seguintes.

## 10. Fica para depois

| Tabela | Para quê |
|---|---|
| `seguidores (seguidor_id, seguido_id, criado_em)` | Social v2. PK das duas colunas, `CHECK (seguidor_id <> seguido_id)` |
| `quero_ouvir (usuario_id, album_id, criado_em)` | Lista "quero ouvir" |
| Contadores de estatística | Se o cálculo na hora ficar caro |
