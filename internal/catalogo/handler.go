package catalogo

import (
	"context"
	"errors"
	"log/slog"
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/marlonseben1/sonora-api/internal/platform/httpx"
	"github.com/marlonseben1/sonora-api/internal/platform/validacao"
)

// Handler traduz HTTP para o Service.
type Handler struct {
	svc *Service
	log *slog.Logger
}

// NewHandler cria o Handler.
func NewHandler(svc *Service, log *slog.Logger) *Handler {
	return &Handler{svc: svc, log: log}
}

// buscar
//
//	@Summary		Busca álbuns
//	@Description	Procura álbuns e EPs no MusicBrainz pelo título ou pelo artista (todas as palavras precisam aparecer). 20 por página, até a página 50. Resultados ficam 24 h em cache. Nada é gravado no banco.
//	@Tags			albuns
//	@Security		Bearer
//	@Produce		json
//	@Param			q		query		string	true	"Texto da busca (até 100 caracteres)"
//	@Param			pagina	query		int		false	"Página, começando em 1"	minimum(1)	maximum(50)	default(1)
//	@Success		200		{object}	PaginaBusca
//	@Failure		401		{object}	httpx.RespostaErro	"naoAutenticado"
//	@Failure		403		{object}	httpx.RespostaErro	"primeiroAcessoPendente ou termosPendentes"
//	@Failure		422		{object}	httpx.RespostaErro	"validacao: q (obrigatorio, muitoLongo), pagina (foraDoIntervalo)"
//	@Failure		429		{object}	httpx.RespostaErro	"limiteRequisicoes"
//	@Failure		503		{object}	httpx.RespostaErro	"catalogoIndisponivel"
//	@Router			/albuns/busca [get]
func (h *Handler) buscar(c *gin.Context) {
	p, err := h.svc.Buscar(c.Request.Context(), c.Query("q"), c.Query("pagina"))
	if err != nil {
		h.responderErro(c, err)
		return
	}
	c.JSON(http.StatusOK, p)
}

// detalhe
//
//	@Summary		Detalhe do álbum
//	@Description	Álbum com artistas e faixas (da edição oficial mais antiga). Na primeira vez, copia do MusicBrainz (pode levar alguns segundos); a cópia é sincronizada de novo quando passa de 30 dias. Se o MusicBrainz estiver fora e já houver cópia, devolve a cópia. Se o álbum foi mesclado em outro no MusicBrainz, a resposta vem com o mbid novo.
//	@Tags			albuns
//	@Security		Bearer
//	@Produce		json
//	@Param			mbid	path		string	true	"MBID do release group"	format(uuid)
//	@Success		200		{object}	Detalhe
//	@Failure		401		{object}	httpx.RespostaErro	"naoAutenticado"
//	@Failure		403		{object}	httpx.RespostaErro	"primeiroAcessoPendente ou termosPendentes"
//	@Failure		404		{object}	httpx.RespostaErro	"albumNaoEncontrado"
//	@Failure		429		{object}	httpx.RespostaErro	"limiteRequisicoes"
//	@Failure		503		{object}	httpx.RespostaErro	"catalogoIndisponivel"
//	@Router			/albuns/{mbid} [get]
func (h *Handler) detalhe(c *gin.Context) {
	d, err := h.svc.Detalhe(c.Request.Context(), c.Param("mbid"))
	if err != nil {
		h.responderErro(c, err)
		return
	}
	c.JSON(http.StatusOK, d)
}

// capa
//
//	@Summary		Capa guardada do álbum
//	@Description	Imagem JPEG da capa que a API guardou do Cover Art Archive, em 250 ou 500 px. O endereço vem pronto na capaUrl dos álbuns (a de 500 troca o tamanho no caminho); o ?v= muda quando a capa muda, então a resposta pode ficar em cache para sempre. Como exige o token, o site baixa a imagem com fetch e mostra como blob.
//	@Tags			albuns
//	@Security		Bearer
//	@Produce		image/jpeg
//	@Param			mbid	path		string	true	"MBID do release group"	format(uuid)
//	@Param			tamanho	path		string	true	"Tamanho em px"	Enums(250, 500)
//	@Param			v		query		string	false	"Versão da capa (só para o cache do navegador)"
//	@Success		200		{file}		binary
//	@Failure		401		{object}	httpx.RespostaErro	"naoAutenticado"
//	@Failure		403		{object}	httpx.RespostaErro	"primeiroAcessoPendente ou termosPendentes"
//	@Failure		404		{object}	httpx.RespostaErro	"capaNaoEncontrada"
//	@Failure		429		{object}	httpx.RespostaErro	"limiteRequisicoes"
//	@Router			/albuns/{mbid}/capa/{tamanho} [get]
func (h *Handler) capa(c *gin.Context) {
	f, err := h.svc.AbrirCapa(c.Param("mbid"), c.Param("tamanho"))
	if err != nil {
		h.responderErro(c, err)
		return
	}
	defer func() { _ = f.Close() }()
	info, err := f.Stat()
	if err != nil {
		h.responderErro(c, err)
		return
	}
	c.Header("Content-Type", "image/jpeg")
	// Troca o no-store que vale para todo o /v1: o ?v= muda quando a capa muda, então a imagem pode ficar em cache
	// para sempre, só no navegador da pessoa.
	c.Header("Cache-Control", "private, max-age=31536000")
	// ServeContent responde 304 ao If-Modified-Since e atende Range.
	http.ServeContent(c.Writer, c.Request, "", info.ModTime(), f)
}

func (h *Handler) responderErro(c *gin.Context, err error) {
	var campos validacao.Erros
	switch {
	case errors.As(err, &campos):
		httpx.AbortarComErro(c, http.StatusUnprocessableEntity, httpx.ErroValidacao(campos))
	case errors.Is(err, ErrAlbumNaoEncontrado):
		httpx.AbortarComErro(c, http.StatusNotFound, httpx.Erro{
			Codigo:   "albumNaoEncontrado",
			Mensagem: "Álbum não encontrado.",
		})
	case errors.Is(err, ErrCapaNaoEncontrada):
		httpx.AbortarComErro(c, http.StatusNotFound, httpx.Erro{
			Codigo:   "capaNaoEncontrada",
			Mensagem: "Capa não encontrada.",
		})
	case errors.Is(err, ErrCatalogoIndisponivel):
		// Fica no log para dar para notar um bloqueio do lado do MusicBrainz.
		h.log.WarnContext(c.Request.Context(), "catálogo indisponível",
			slog.String("requestId", c.GetString("requestId")), slog.Any("erro", err))
		httpx.AbortarComErro(c, http.StatusServiceUnavailable, httpx.Erro{
			Codigo:   "catalogoIndisponivel",
			Mensagem: "O catálogo de álbuns está fora do ar. Tente de novo em instantes.",
		})
	case errors.Is(err, context.Canceled):
		// O site desistiu da request (a pessoa continuou digitando na busca) e ninguém vai ler
		// a resposta. 499 é a convenção do nginx para "o cliente fechou a conexão".
		c.AbortWithStatus(499)
	default:
		h.log.ErrorContext(c.Request.Context(), "erro interno",
			slog.String("requestId", c.GetString("requestId")), slog.Any("erro", err))
		httpx.AbortarComErro(c, http.StatusInternalServerError, httpx.ErroInterno)
	}
}
