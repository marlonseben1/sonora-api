# Sonora — Visão de produto

> Status: **rascunho v0.2** (2026-12-15). Decisões marcadas com ✅ foram tomadas; itens com ❓ estão em aberto.

## O que é

Um "Letterboxd de álbuns": a pessoa registra os **álbuns** que escuta, dá uma **nota em meias estrelas**, escreve um comentário se quiser, acompanha tudo num **diário** e monta um **top 4** de álbuns favoritos no perfil.

- ✅ O MVP é um **site React responsivo**, instalável no celular como **PWA**. Um app em Flutter vem depois, consumindo a mesma API.
- ✅ O MVP é **pessoal**: perfil, busca, escutas, diário e top 4. Seguir pessoas e feed de amigos ficam para a v2, com o banco já preparado.
- ✅ Perfis são vistos **só por quem está logado** (`/@usuario`), só leitura.

## Princípios

1. **Registrar é rápido.** Do álbum aberto até a escuta salva: um toque para abrir, um para a nota, um para salvar. A data já vem como hoje.
2. **Catálogo aberto.** Álbuns, artistas e capas vêm do MusicBrainz e do Cover Art Archive, que são abertos e gratuitos. A Sonora guarda uma cópia só do que alguém usou.
3. **Estados honestos.** Toda tela tem carregando, vazio, erro e sem conexão desenhados. Nenhuma tela em branco e nenhum erro técnico cru para o usuário.
4. **Segurança sem atalho.** Sem senha para vazar (só Google), sessão em cookie `HttpOnly`, autorização sempre no backend.

## Glossário (linguagem do domínio)

Os termos ficam em PT-BR na conversa, na UI **e no código**: tabelas, rotas, campos do JSON e tipos usam o nome entre parênteses, sem acento. Inglês só para o que é técnico (token, handler, service, cursor).

| Termo | Definição |
|---|---|
| **Usuário** (`Usuario`, tabela `usuarios`) | Conta autenticada pelo Google. Tem nome de exibição, nome de usuário (o `@`), bio. |
| **Nome de usuário** (`nomeUsuario`) | O identificador do perfil, usado no link `/@usuario`. Único. Regras em `api-04-banco-de-dados.md` (`usuarios`): 3 a 20 caracteres, troca a cada 30 dias. |
| **Perfil** (`Perfil`) | O que outras pessoas logadas veem de um usuário: cabeçalho, top 4, estatísticas e diário. |
| **Álbum** (`Album`) | Um lançamento do catálogo. Corresponde a um *release group* do MusicBrainz (o álbum "abstrato", sem distinguir edições). |
| **Artista** (`Artista`) | Quem assina o álbum. Um álbum pode ter mais de um (crédito do MusicBrainz). |
| **Escuta** (`Escuta`) | Registro de que a pessoa ouviu um álbum numa data, com **nota** obrigatória e **comentário** opcional. O mesmo álbum pode ter várias escutas (re-escuta), cada uma com nota própria. |
| **Nota** (`nota`) | De 0,5 a 5 estrelas, em passos de meia estrela. No banco e na API é um inteiro de 1 a 10. |
| **Nota atual** | A nota da escuta mais recente daquele álbum que tem nota. É a que aparece no álbum e no perfil. |
| **Diário** (`Diario`) | Lista das escutas da pessoa, da mais recente para a mais antiga, agrupada por mês e dia. |
| **Top 4** (`Favoritos`) | Até 4 álbuns em ordem, escolhidos **só no Editar perfil**. Não existe botão "Favoritar" em outras telas e não existem músicas favoritas. |
| **Catálogo** | A cópia local dos álbuns e artistas trazidos do MusicBrainz quando alguém os usa. |
| **Seguir / Feed** (v2) | Seguir outra pessoa sem aprovação e ver as escutas dela num feed. Fora do MVP. |

## Escopo do MVP

**Dentro:**
- Entrar com Google. Primeiro acesso: escolher nome de usuário e nome de exibição e aceitar os termos
- Buscar álbuns no catálogo do MusicBrainz e abrir o detalhe (capa, artista, ano, faixas)
- Registrar, editar e excluir escutas (data, nota em meias estrelas, comentário)
- Diário com todas as escutas
- Perfil com top 4, estatísticas (total de escutas, média, distribuição das notas) e escutas recentes
- Editar perfil: nome de exibição, nome de usuário, bio, top 4
- Perfil de outras pessoas por link, só leitura, para quem está logado
- Instalar como PWA no celular
- Conta: sair, sair de todos os dispositivos, exportar dados e excluir conta (LGPD)

**Fora do MVP (backlog):**
- Seguir pessoas, feed de amigos, "popular entre amigos" (v2)
- Feed com "popular na semana" ou lançamentos
- Escuta de música avulsa e músicas favoritas
- Lista "quero ouvir"
- Curtir e comentar escutas de outras pessoas
- Registrar escuta sem internet (fila offline)
- Importar histórico (Last.fm, Spotify)
- App Flutter
- Idioma inglês (os textos do site já nascem separados para i18n)
