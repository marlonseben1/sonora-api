# Sonora — Requisitos

> Rascunho v0.2 (2026-12-15). IDs são estáveis: referencie `RF-ESC-03`, `RNF-SEC-02` etc. em issues, PRs e testes.
> Prioridade: **M** = MVP, **v2** = social/depois. ❓ = depende de uma decisão em aberto.
>
> Requisitos só de tela (acessibilidade, compartilhar, placeholder de capa, botão Salvar travado) ficam em `sonora-web/docs/web-04-requisitos.md`, com os mesmos IDs.

## Requisitos funcionais

### Autenticação e conta (AUTH)
| ID | Requisito | Prio |
|---|---|---|
| RF-AUTH-01 | Entrar com Google. O backend valida o token do Google (`aud`, `iss`, `exp`, `email_verified`). | M |
| RF-AUTH-02 | No primeiro acesso, escolher nome de usuário e nome de exibição e aceitar Termos de Uso e Política de Privacidade antes de usar o resto do site, numa tela só. | M |
| RF-AUTH-03 | Sessão com access token curto (só na memória da aba) + refresh token rotativo com detecção de reuso, em cookie `HttpOnly`. | M |
| RF-AUTH-04 | Sair deste dispositivo e sair de todos os dispositivos. | M |
| RF-AUTH-05 | Aceite dos termos guardado com versão e data; novo aceite quando a versão mudar. | M |
| RF-AUTH-06 | Excluir a conta pelo site, com carência. | M |
| RF-AUTH-07 | Exportar meus dados (LGPD, art. 18). | M |
| RF-AUTH-08 | Listar sessões ativas (dispositivo, último uso) e encerrar uma específica. | v2 |
| RF-AUTH-09 | No primeiro acesso, o campo de nome de usuário já vem preenchido com uma sugestão livre, gerada a partir do nome da conta Google. A pessoa pode trocar. A sugestão é o nome sem acentos nem espaços, cortado em 20 (`anasouza`); se estiver em uso ou reservado, `ana.souza` e depois `anasouza` + 2 dígitos. Sem nome, usa a parte do e-mail antes do @. | M |

### Perfil (PERF)
| ID | Requisito | Prio |
|---|---|---|
| RF-PERF-01 | Editar nome de exibição (1 a 30 caracteres), nome de usuário (3 a 20 caracteres: minúsculas, números, `_` e `.`, começando com letra; no máximo uma troca a cada 30 dias, contando o primeiro acesso) e bio (até 160 caracteres). | M |
| RF-PERF-02 | Ver se um nome de usuário está livre enquanto digita. | M |
| RF-PERF-03 | Montar o top 4: adicionar (pela busca), remover e reordenar até 4 álbuns. Só no Editar perfil. | M |
| RF-PERF-04 | Perfil mostra cabeçalho, top 4, estatísticas e escutas recentes. | M |
| RF-PERF-05 | Perfil de outra pessoa em `/@usuario`, só leitura, **só para quem está logado**. Sem login, vai para Entrar e volta ao perfil depois. Usuário inexistente ou conta em exclusão mostra "perfil não encontrado". | M |
| RF-PERF-07 | Foto de perfil própria. | v2 |

### Catálogo (CAT)
| ID | Requisito | Prio |
|---|---|---|
| RF-CAT-01 | Buscar álbuns por título e/ou artista, com resultados do MusicBrainz. | M |
| RF-CAT-02 | A busca mostra capa, título, artista, ano e tipo. | M |
| RF-CAT-03 | Detalhe do álbum: capa, título, artistas, ano, tipo e lista de faixas. | M |
| RF-CAT-04 | No detalhe, ver minhas escutas daquele álbum e a nota atual. | M |
| RF-CAT-06 | A API guarda uma cópia do álbum no primeiro uso e atualiza periodicamente. | M |

### Escutas e diário (ESC)
| ID | Requisito | Prio |
|---|---|---|
| RF-ESC-01 | Registrar escuta de um álbum: data (padrão hoje, nunca no futuro), **nota obrigatória** de 0,5 a 5 em meias estrelas e comentário opcional de até 500 caracteres. | M |
| RF-ESC-02 | Registrar o mesmo álbum mais de uma vez; cada escuta tem nota própria. | M |
| RF-ESC-03 | Editar e excluir uma escuta minha (excluir pede confirmação). | M |
| RF-ESC-04 | Diário: minhas escutas da mais recente para a mais antiga, agrupadas por mês e dia, com rolagem infinita. | M |
| RF-ESC-05 | Diário de outra pessoa pelo perfil dela, só leitura, para quem está logado. | M |
| RF-ESC-06 | Nota atual do álbum = nota da escuta mais recente. | M |
| RF-ESC-08 | Registrar escuta sem internet e enviar quando voltar. | v2 |

### Social (SOC)
| ID | Requisito | Prio |
|---|---|---|
| RF-SOC-01 | Seguir e deixar de seguir pessoas, sem aprovação. | v2 |
| RF-SOC-02 | Feed com as escutas de quem eu sigo e "popular entre amigos". | v2 |
| RF-SOC-03 | Contadores de seguidores e seguindo no perfil. | v2 |

## Requisitos não funcionais

### Segurança (SEC)
| ID | Requisito | Prio |
|---|---|---|
| RNF-SEC-01 | Autorização **sempre no service** da API: toda escrita confere que o recurso é do usuário autenticado. Nunca confiar em ID vindo do cliente para decidir dono. | M |
| RNF-SEC-02 | Refresh token guardado só como hash (SHA-256); reuso de um refresh antigo revoga a sessão inteira. | M |
| RNF-SEC-03 | CORS com lista fixa de origens; `Origin` conferido nas rotas que usam cookie. | M |
| RNF-SEC-04 | Headers de segurança: `Strict-Transport-Security` (em produção), `X-Content-Type-Options: nosniff`, `Cache-Control: no-store` nas respostas da API (`/v1`); CSP no site. | M |
| RNF-SEC-05 | Limite de tamanho do corpo (64 KB) e rejeição de campos desconhecidos no JSON. | M |
| RNF-SEC-06 | Rate limit no login, na busca e nas escritas. | M |
| RNF-SEC-07 | Segredos só por variável de ambiente; nada de segredo no repositório nem na imagem Docker. | M |
| RNF-SEC-08 | Usuário do banco da aplicação sem permissão de DDL (privilégio mínimo); migrações rodam com outro usuário. | M |
| RNF-SEC-09 | Container da API roda como usuário sem privilégio, sem shell (distroless). | M |
| RNF-SEC-10 | Comentários e bio renderizados como texto (sem HTML), nos dois lados. | M |

### Privacidade / LGPD (PRIV)
| ID | Requisito | Prio |
|---|---|---|
| RNF-PRIV-01 | Guardar só o necessário: e-mail e `sub` do Google, nome de exibição, nome de usuário, bio, escutas, top 4. | M |
| RNF-PRIV-02 | E-mail nunca aparece no perfil nem em resposta sobre outra pessoa. | M |
| RNF-PRIV-03 | Exclusão apaga os dados pessoais e as escutas de verdade, não só marca como excluído. | M |
| RNF-PRIV-04 | Logs sem token, sem e-mail e sem corpo de requisição. | M |
| RNF-PRIV-05 | Termos de Uso e Política de Privacidade publicados antes de abrir ao público. | M |

### Desempenho e confiabilidade (DES)
| ID | Requisito | Prio |
|---|---|---|
| RNF-DES-01 | P95 abaixo de 300 ms nas rotas que não dependem do MusicBrainz. | M |
| RNF-DES-02 | A API respeita o limite de 1 req/s do MusicBrainz em qualquer carga (fila global) e se identifica no `User-Agent`. | M |
| RNF-DES-03 | MusicBrainz fora do ar não derruba o resto: perfil, diário e álbuns já copiados continuam funcionando; com o Cover Art Archive fora, as capas guardadas continuam aparecendo; a busca mostra erro amigável. | M |
| RNF-DES-04 | Listas que crescem (diário) paginam por cursor, nunca por offset. | M |
| RNF-DES-05 | Site: primeira carga abaixo de 200 KB de JS comprimido na rota inicial; rotas e dialogs pesados com `lazy`. | M |
| RNF-DES-06 | Backup diário do banco, com restauração testada. | M |

### Manutenibilidade e operação (OPS)
| ID | Requisito | Prio |
|---|---|---|
| RNF-OPS-01 | `docker compose up` sobe o ambiente de dev; um comando para rodar a API e um para os testes (Makefile). | M |
| RNF-OPS-02 | Imagem da API com multi-stage build; imagem final só com o binário. | M |
| RNF-OPS-03 | Imagem do site com build em Node e serviço em nginx. | M |
| RNF-OPS-04 | Migrações versionadas e revisáveis; nunca alterar uma migração já aplicada. | M |
| RNF-OPS-05 | `GET /healthz` (processo vivo) e `GET /readyz` (banco acessível) para o orquestrador. | M |
| RNF-OPS-06 | Logs estruturados com `requestId` em toda resposta. | M |
| RNF-OPS-07 | CI roda lint, testes e build da imagem em todo PR. | M |
