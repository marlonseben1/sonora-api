# Sonora — Endpoints da API (MVP)

> Rascunho v0.2 (2026-12-15). Convenções em `api-03-arquitetura.md` (seção 2.5). O contrato formal é **gerado do código Go** com anotações nos handlers (swaggo); este documento é o mapa para escrever os handlers.

## 1. Como ler

- **Quem**: `público` (sem login: só sistema e o início do login), `cookie` (só o cookie de refresh, rotas de `/v1/auth`), `logado` (`Authorization: Bearer <access token>`), `dono` (logado **e** dono do recurso; conferido no service).
- Toda rota `logado` exige primeiro acesso concluído e termos aceitos, **menos** as de `/v1/minha-conta` que servem para concluir isso, `POST /v1/auth/sair-de-todos` (derrubar as próprias sessões nunca fica bloqueado) e excluir a conta e exportar os dados (direitos da LGPD que não dependem de aceitar termos novos; essas duas exigem só o primeiro acesso). Sem isso: `403 primeiroAcessoPendente` ou `403 termosPendentes`.
- JSON em `camelCase` PT-BR; datas com hora em RFC 3339 UTC; `ouvidaEm` em `AAAA-MM-DD`; nota de 1 a 10.
- Álbum sempre identificado pelo **MBID** do release group.
- Erros no envelope do projeto de referência: `{ "erro": { "codigo", "mensagem", "campos" } }` (seção 9).
- RF: requisito atendido (`api-02-requisitos.md`).

## 2. Sistema

| Método | Rota | Quem | O que faz | RF |
|---|---|---|---|---|
| GET | `/healthz` | público | Processo vivo (não toca no banco) | OPS-05 |
| GET | `/readyz` | público | Banco acessível | OPS-05 |

## 3. Login e sessão (`/v1/auth`, termos técnicos)

| Método | Rota | Quem | O que faz | RF |
|---|---|---|---|---|
| GET | `/v1/auth/google/iniciar?voltarPara=` | público | Gera `state` + PKCE, guarda em cookie curto assinado e redireciona (302) para o Google. `voltarPara` só aceita caminho relativo do site | AUTH-01 |
| GET | `/v1/auth/google/retorno?code=&state=` | público | Confere `state`, troca o `code`, valida o ID token, acha ou cria usuário + identidade, cria sessão, grava o cookie `sonora_rt` e redireciona para o site (`/entrar/concluido` ou `/primeiro-acesso`, com `?voltarPara=` se veio no início). Conta em exclusão: cancela a exclusão. Falha: redireciona para `/entrar?erro=` (tabela abaixo) | AUTH-01, AUTH-02 |
| POST | `/v1/auth/refresh` | cookie | Rotaciona o refresh (cookie novo) e devolve `{ accessToken, expiraEm }`. Refresh já usado → revoga a sessão e `401 sessaoRevogada` | AUTH-03 |
| POST | `/v1/auth/sair` | cookie | Revoga a sessão atual e apaga o cookie | AUTH-04 |
| POST | `/v1/auth/sair-de-todos` | logado | Revoga todas as sessões do usuário | AUTH-04 |

O access token de uma sessão revogada continua válido até expirar (no máximo 15 min). É o custo de não consultar o banco em toda requisição; aceitável no MVP.

Falhas no retorno do Google (o site lê o `?erro=` em `/entrar`):

| Situação | Redireciona para |
|---|---|
| Pessoa cancelou no Google | `/entrar` (sem mensagem) |
| `state` ausente, errado ou expirado (mais de 10 min na tela do Google), ou `code` recusado | `/entrar?erro=loginExpirado` |
| Conta Google com e-mail não verificado | `/entrar?erro=emailNaoVerificado` |
| Mais de 10 tentativas por minuto do mesmo IP em `/v1/auth/google/*` | `/entrar?erro=limiteRequisicoes` |
| Google fora ou qualquer outra falha | `/entrar?erro=erroInterno` |

## 4. Minha conta (`/v1/minha-conta`)

| Método | Rota | Quem | O que faz | RF |
|---|---|---|---|---|
| GET | `/v1/minha-conta` | logado | `{ id, email, nomeExibicao, nomeUsuario, bio, nomeUsuarioTrocavelEm, primeiroAcessoPendente, termosPendentes: [{ documento, versao }], nomeUsuarioSugerido? }`. `termosPendentes` traz as versões vigentes ainda não aceitas (é o que o site manda de volta nos aceites). `nomeUsuarioSugerido` só vem com o primeiro acesso pendente e não reserva o nome | PERF-01, AUTH-09 |
| POST | `/v1/minha-conta/primeiro-acesso` | logado | `{ nomeUsuario, nomeExibicao, aceites: [{ documento, versao }], declaroIdadeMinima }`. Os aceites precisam cobrir a versão vigente dos dois documentos; `declaroIdadeMinima: true` é a pessoa declarando ter **18 anos ou mais** (não é gravado: sem ele, o primeiro acesso não conclui). Devolve a conta, como o `GET`. Só funciona uma vez | AUTH-02, AUTH-05 |
| GET | `/v1/minha-conta/nome-usuario-disponivel?valor=` | logado | `{ disponivel, motivo? }` (`emUso`, `invalido`, `reservado`) |  PERF-02 |
| PATCH | `/v1/minha-conta` | logado | Altera `nomeExibicao`, `nomeUsuario`, `bio` (só os campos enviados; `null` conta como não enviado). Devolve a conta, como o `GET`. Nome de usuário só troca 30 dias depois da última escolha, contando o primeiro acesso: antes disso `422` com `trocaNomeUsuarioCedo`, e o site mostra a data liberada a partir do `nomeUsuarioTrocavelEm` do `GET`. Mandar o nome atual não conta como troca. `bio` até 160 caracteres, aceita quebra de linha, espaços das pontas cortados, vazia limpa. Primeiro acesso pendente → `403 primeiroAcessoPendente`; termos pendentes não bloqueiam. 60/min por usuário | PERF-01 |
| POST | `/v1/minha-conta/aceites` | logado | `{ aceites: [{ documento, versao }] }`. Aceita versões novas dos documentos; só a versão vigente é aceita (`422` com `aceites: obrigatorio` para as outras). `204` | AUTH-05 |
| GET | `/v1/minha-conta/favoritos` | logado | `{ albuns: [{ mbid, titulo, credito, ano, capaUrl }] }`: o top 4 em ordem, o primeiro é o 1º lugar. Sem buracos: com menos de 4, as últimas posições estão vazias | PERF-03 |
| PUT | `/v1/minha-conta/favoritos` | logado | `{ albuns: [mbid, …] }` com até 4, em ordem. Substitui o top 4 inteiro; lista vazia limpa. Tirar um álbum do meio faz os de baixo subirem. Copia do catálogo os álbuns que faltarem e devolve o top 4 salvo, como o `GET`. `422` com `albuns`: `obrigatorio` (sem a lista), `favoritosDemais`, `favoritoRepetido` (também quando dois MBIDs caem na mesma cópia do álbum). Álbum que não existe → `404 albumNaoEncontrado`; MusicBrainz fora → `503 catalogoIndisponivel`, e o top 4 de antes fica | PERF-03 |
| GET | `/v1/minha-conta/escutas?cursor=&limite=` | logado | Meu diário (mais recente primeiro) | ESC-04 |
| GET | `/v1/minha-conta/exportacao` | logado | Baixa um JSON com tudo o que a Sonora guarda da pessoa: `{ exportadoEm, conta, identidades, sessoes, aceites, favoritos, escutas }`. `conta` traz o e-mail; `identidades`, o login com o Google (`provedor`, `sub`, `email`); `sessoes`, os aparelhos (`userAgent`, datas, revogação), inclusive os revogados que a limpeza ainda não apagou. Os segredos de sessão (hash dos refresh) nunca vão. Vem com `Content-Disposition: attachment` e o arquivo `sonora-<nomeUsuario>-<AAAA-MM-DD>.json` (o CORS expõe esse header, e o site salva com esse nome). Primeiro acesso pendente → `403`; termos pendentes não bloqueiam. 5/dia por usuário | AUTH-07 |
| DELETE | `/v1/minha-conta` | logado | `{ confirmacao: "<nomeUsuario>" }` (espaços das pontas ignorados). Agenda a exclusão em 7 dias e revoga as sessões; `204`. Confirmação vazia ou diferente → `422` com `confirmacao`: `obrigatorio` ou `confirmacaoIncorreta`. Primeiro acesso pendente → `403`; termos pendentes não bloqueiam. Depois do pedido, o access token que sobrou dá `401` em todas as rotas que leem a conta, até a pessoa entrar de novo (o que cancela a exclusão) | AUTH-06 |

## 5. Catálogo (`/v1/albuns`)

| Método | Rota | Quem | O que faz | RF |
|---|---|---|---|---|
| GET | `/v1/albuns/busca?q=&pagina=` | logado | Proxy da busca do MusicBrainz (fila de 1 req/s, cache de 24 h). Só **álbum e EP**. `{ itens, pagina, temMais }`, 20 por página, até a página 50. Itens: `{ mbid, titulo, credito, ano, tipoPrimario, tiposSecundarios, capaUrl }`. Nada é gravado no banco | CAT-01, CAT-02 |
| GET | `/v1/albuns/{mbid}` | logado | Detalhe com faixas. Copia/re-sincroniza do MusicBrainz se preciso. MusicBrainz fora + cópia existente → devolve a cópia | CAT-03, CAT-06 |
| GET | `/v1/albuns/{mbid}/capa/{250\|500}?v=` | logado | Capa guardada no volume da API. `Cache-Control: private, max-age=31536000`. `404 capaNaoEncontrada` se ainda não foi guardada, o álbum não tem capa ou o tamanho não é 250 nem 500 | CAT-03 |
| GET | `/v1/albuns/{mbid}/minhas-escutas` | logado | `{ notaAtual, escutas: [...] }` do usuário para esse álbum | CAT-04, ESC-06 |

Validação da busca (`422 validacao`): `q` vazio (depois de tirar espaços) → `obrigatorio`; mais de 100 caracteres → `muitoLongo`; `pagina` fora de 1–50 ou não numérica → `foraDoIntervalo`. MBID mal formado no detalhe responde `404 albumNaoEncontrado`. Álbum mesclado no MusicBrainz: o detalhe pelo MBID antigo responde com o `mbid` novo, e o site deve usar o da resposta. As três rotas exigem o primeiro acesso concluído e os termos em dia (`403`).

Capas: todo objeto de álbum traz `capaUrl`, e o site usa só ela. Álbum copiado com capa guardada → `/v1/albuns/{mbid}/capa/250?v=…` (a de 500 px troca o tamanho no caminho). Álbum ainda não copiado ou com download pendente (como na busca) → URL do Cover Art Archive (`https://coverartarchive.org/release-group/{mbid}/front-250`). Sem capa → `null`, e o site mostra o placeholder. A rota da capa exige login: o site baixa a imagem com o token e mostra como `blob`; só a URL do Cover Art Archive vai num `<img>` comum.

## 6. Escutas (`/v1/escutas`)

| Método | Rota | Quem | O que faz | RF |
|---|---|---|---|---|
| POST | `/v1/escutas` | logado | `{ albumMbid, ouvidaEm, nota, comentario? }` → `201` com a escuta. **Nota obrigatória** (1–10), comentário até 500. Copia o álbum se ainda não existir | ESC-01, ESC-02 |
| PATCH | `/v1/escutas/{id}` | dono | Altera `ouvidaEm`, `nota`, `comentario` (`null` limpa só o comentário; a nota não pode ficar vazia) | ESC-03 |
| DELETE | `/v1/escutas/{id}` | dono | Exclui. `204` | ESC-03 |

Escuta de outra pessoa em `PATCH`/`DELETE` responde **`404 escutaNaoEncontrada`**, igual a uma que não existe (não revela que existe).

Regras das escutas:
- **`ouvidaEm`** é só o dia (`AAAA-MM-DD`). Em outro formato, a resposta é `400 requisicaoInvalida`, e o mesmo vale para `albumMbid` que não é UUID.
  - Antes de 1900-01-01: `422 foraDoIntervalo`.
  - No futuro: `422 dataNoFuturo`. A API não sabe o fuso do aparelho, então aceita até "hoje" no fuso mais adiantado (UTC+14). O site impede data futura no seletor.
- **`comentario`**: até 500 caracteres. Aceita quebra de linha e tab; outro caractere de controle dá `422 caractereInvalido`. Os espaços das pontas são cortados, e comentário vazio vira `null`.
- **`POST`**: valida tudo antes de copiar o álbum. A cópia usa o mesmo caminho do detalhe, então também pode responder `404 albumNaoEncontrado` ou `503 catalogoIndisponivel`.
- **Diário** (`GET /v1/minha-conta/escutas`): ordena por `ouvidaEm` e depois pela ordem de registro, mais recente primeiro.
  - `limite` padrão 20, de 1 a 50; fora disso, `422 foraDoIntervalo`.
  - Cursor adulterado: `400 requisicaoInvalida`.
- **`GET /v1/albuns/{mbid}/minhas-escutas`** não chama o MusicBrainz. Álbum sem escuta (ou ainda sem cópia) volta com `notaAtual: null` e lista vazia.
- Todas exigem o primeiro acesso concluído e os termos em dia (`403`). As três escritas dividem um limite de 60/min por usuário.

## 7. Perfis (`/v1/perfis`, só logado)

| Método | Rota | Quem | O que faz | RF |
|---|---|---|---|---|
| GET | `/v1/perfis/{nomeUsuario}` | logado | `{ nomeExibicao, nomeUsuario, bio, favoritos[4], estatisticas, escutasRecentes[8], ehVoce }`. **Sem e-mail.** Conta em exclusão ou sem primeiro acesso → `404` | PERF-04, PERF-05 |
| GET | `/v1/perfis/{nomeUsuario}/escutas?cursor=&limite=` | logado | Diário de outra pessoa, só leitura, com as mesmas páginas, limites e erros do meu diário | ESC-05 |

- `ehVoce` é `true` quando o perfil é de quem chamou (o site usa para mostrar "Editar perfil"). Sem login, o site manda para `/entrar?voltarPara=/@usuario`.
- `favoritos`: o top 4 como no `GET /v1/minha-conta/favoritos` (em ordem, sem buracos, de 0 a 4 álbuns).
- `estatisticas`: `{ totalEscutas, media, distribuicao }` (exemplo na seção 8). Cada escuta conta, inclusive as repetidas do mesmo álbum. `media` em estrelas com uma casa (`3.8`), arredondada (3,75 vira 3,8); `null` sem escutas. `distribuicao` tem sempre 10 contagens: a 1ª é ½ estrela e a 10ª, 5 estrelas.
- `escutasRecentes`: as 8 mais recentes, no formato do diário (o site mostra 6 no celular).
- Nome de usuário com maiúsculas acha o perfil (`/@Ana.Souza` abre `ana.souza`).
- Quem troca de nome de usuário libera o antigo na hora: `/@antigo` dá `404 perfilNaoEncontrado` até outra pessoa escolher esse nome, e aí abre o perfil dela. Sem redirecionamento no MVP.
- As duas exigem o primeiro acesso concluído e os termos em dia (`403`).

## 8. Formato de alguns objetos

```json
// Escuta
{ "id": "0193…", "album": { "mbid": "…", "titulo": "Clube da Esquina", "credito": "Milton Nascimento & Lô Borges", "ano": 1972,
             "capaUrl": "/v1/albuns/…/capa/250?v=1765836600" },
  "ouvidaEm": "2026-12-15", "nota": 9, "comentario": "…", "criadoEm": "2026-12-15T22:10:00Z", "atualizadoEm": "…" }

// Álbum (detalhe)
{ "mbid": "…", "titulo": "Clube da Esquina", "credito": "Milton Nascimento & Lô Borges",
  "artistas": [ { "mbid": "…", "nome": "Milton Nascimento" }, { "mbid": "…", "nome": "Lô Borges" } ],
  "ano": 1972, "dataLancamento": "1972-03", "tipoPrimario": "Album", "tiposSecundarios": [],
  "faixas": [ { "disco": 1, "posicao": 1, "titulo": "Tudo Que Você Podia Ser", "duracaoMs": 178000 } ],
  "capaUrl": "https://coverartarchive.org/release-group/…/front-250" }   // ano, dataLancamento, duracaoMs e capaUrl podem ser null

// Estatísticas
{ "totalEscutas": 70, "media": 3.8, "distribuicao": [0, 1, 0, 2, 3, 5, 14, 20, 15, 10] }   // índice 0 = nota 1 (½ estrela)

// Página com cursor
{ "itens": [ … ], "proximoCursor": "MjAyNi0xMi0xNXwwMTkz…" }   // null = acabou
```

## 9. Erros (envelope do projeto de referência)

```json
{ "erro": { "codigo": "validacao", "mensagem": "Confira os campos destacados.",
            "campos": { "nomeUsuario": "reservado", "bio": "muitoLongo" } } }
```

- `codigo`: estável, camelCase; é o que o site usa (mapa `codigo → texto` no `normalize`). `mensagem`: texto de apoio, nunca detalhe interno.
- Sem campo de tipo ou gravidade: o site decide como mostrar (erro, aviso, serviço fora) pelo `codigo` e pelo status HTTP. Se um dia houver resposta com erro por item, onde o status não basta, o campo entra nessa resposta.
- `campos`: só em `validacao`; o site chama `setError` do React Hook Form para cada campo.

| Status | `codigo` | Quando |
|---|---|---|
| 400 | `requisicaoInvalida` | JSON malformado, campo desconhecido, corpo acima de 64 KB, data fora de `AAAA-MM-DD`, UUID mal formado no corpo, cursor adulterado |
| 401 | `naoAutenticado` | Sem token ou token inválido/expirado (o site tenta o refresh) |
| 401 | `sessaoRevogada` | Refresh de sessão revogada, expirada ou com reuso detectado |
| 403 | `primeiroAcessoPendente` | Rota que exige nome de usuário escolhido |
| 403 | `termosPendentes` | Versão nova dos termos não aceita |
| 403 | `origemNaoPermitida` | `Origin` fora da lista nas rotas com cookie |
| 404 | `albumNaoEncontrado` | MBID inexistente no MusicBrainz |
| 404 | `capaNaoEncontrada` | Capa não guardada (ainda não baixada ou álbum sem capa) ou tamanho inválido |
| 404 | `escutaNaoEncontrada` | Não existe **ou** não é sua |
| 404 | `perfilNaoEncontrado` | Nome de usuário inexistente, conta em exclusão |
| 409 | `nomeUsuarioEmUso` | Nome já escolhido por outra pessoa |
| 409 | `primeiroAcessoJaConcluido` | Repetiu o primeiro acesso |
| 422 | `validacao` | Erros por campo em `campos` (`obrigatorio`, `muitoLongo`, `caractereInvalido`, `foraDoIntervalo`, `dataNoFuturo`, `nomeUsuarioInvalido`, `reservado`, `trocaNomeUsuarioCedo`, `favoritoRepetido`, `favoritosDemais`, `confirmacaoIncorreta`) |
| 429 | `limiteRequisicoes` | Rate limit (com `Retry-After`) |
| 503 | `catalogoIndisponivel` | MusicBrainz fora ou fila cheia, sem cópia local |
| 500 | `erroInterno` | Qualquer outro. Detalhe só no log, com o `requestId` |

## 10. Limites de uso (rate limit; em memória)

| Rota | Limite |
|---|---|
| `/v1/auth/google/*` | 10/min por IP, somando início e retorno. São páginas do navegador: o excesso redireciona para `/entrar?erro=limiteRequisicoes` em vez do `429` |
| `/v1/auth/refresh` | 30/min por IP |
| `/v1/albuns/busca` | 30/min por usuário (além da fila global de 1 req/s ao MusicBrainz) |
| `/v1/albuns/{mbid}` | 60/min por usuário |
| Escritas (`POST`/`PATCH`/`PUT`/`DELETE`) | 60/min por usuário |
| `/v1/perfis/*` | 120/min por usuário |
| `/v1/minha-conta/exportacao` | 5/dia por usuário: até 5 de uma vez, e depois volta uma a cada ~5 h (o mesmo balde dos limites por minuto) |
| `/v1/albuns/{mbid}/capa/*` | 600/min por usuário (o cache do navegador e do service worker absorve a maior parte) |

## 11. Checklist de autorização (vira teste de service)

- [ ] `PATCH`/`DELETE /v1/escutas/{id}` de outro usuário → `404`, e a escuta continua igual.
- [ ] `POST /v1/escutas` ignora qualquer `usuarioId` no corpo (campo desconhecido → `400`).
- [ ] `PUT /v1/minha-conta/favoritos` só mexe no top 4 de quem chamou.
- [ ] `GET /v1/perfis/{nomeUsuario}` nunca devolve e-mail, `id` interno de usuário ou `exclusaoAgendadaEm`.
- [ ] Perfil de conta em exclusão → `404` no perfil e no diário.
- [ ] `/v1/perfis/*` sem login → `401`.
- [ ] Usuário sem primeiro acesso → `403` em escutas, catálogo e favoritos.
- [ ] Refresh já usado → `401 sessaoRevogada` **e** a sessão inteira fica revogada (o refresh mais novo também deixa de funcionar).
- [ ] `voltarPara` com URL absoluta ou `//outro.site` é ignorado (sem open redirect).
- [ ] `state` errado ou ausente no retorno do Google → erro, sem criar sessão.
- [ ] Rotas com cookie rejeitam `Origin` fora da lista.
- [ ] Nota ausente ou fora de 1–10, `ouvidaEm` no futuro e comentário acima de 500 → `422`.
- [ ] Trocar o nome de usuário antes de 30 dias da última escolha → `422 trocaNomeUsuarioCedo`.

## 12. Resumo

**~25** rotas no MVP: 2 de sistema, 5 de login e sessão, 10 de minha conta, 3 de catálogo, 3 de escutas e 2 de perfis.
