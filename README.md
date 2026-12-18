# sonora-api

API da **Sonora**, um diário de álbuns: entre com Google, registre o que você escutou com nota e
comentário, monte seu top 4 e acompanhe tudo num diário.

> Em desenvolvimento: o esqueleto da API e o login com Google estão prontos; o resto das funcionalidades vem a seguir. Para rodar,
> veja a seção Comandos do [CLAUDE.md](CLAUDE.md).

## Documentação

- [Visão do produto](docs/api-01-visao-produto.md)
- [Requisitos](docs/api-02-requisitos.md)
- [Arquitetura](docs/api-03-arquitetura.md)
- [Banco de dados](docs/api-04-banco-de-dados.md)
- [Endpoints](docs/api-05-endpoints.md)

Telas, design system, protótipo navegável, logo e as decisões do site ficam no repo `sonora-web`,
pasta `docs/`.

## Stack

Go, Gin, GORM, goose, PostgreSQL. Catálogo do [MusicBrainz](https://musicbrainz.org) e capas do
[Cover Art Archive](https://coverartarchive.org). Docker com build multi-stage.

O frontend fica em [`sonora-web`](../sonora-web).
