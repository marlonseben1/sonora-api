package escutas

import (
	"context"
	"errors"
	"log/slog"
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/marlonseben1/sonora-api/internal/catalogo"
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

// registrar
//
//	@Summary		Registra uma escuta
//	@Description	nota vai de 1 (½ estrela) a 10 (5 estrelas). ouvidaEm é só o dia (AAAA-MM-DD), a partir de 1900-01-01 e nunca no futuro. comentario tem até 500 caracteres, aceita quebra de linha e vazio vira null. Se o álbum ainda não tem cópia local, ele é copiado do MusicBrainz antes (pode levar alguns segundos).
//	@Tags			escutas
//	@Security		Bearer
//	@Accept			json
//	@Produce		json
//	@Param			corpo	body		NovaEscuta	true	"A escuta"
//	@Success		201		{object}	Escuta
//	@Failure		400		{object}	httpx.RespostaErro	"requisicaoInvalida (inclui data fora do formato AAAA-MM-DD e albumMbid que não é UUID)"
//	@Failure		401		{object}	httpx.RespostaErro	"naoAutenticado"
//	@Failure		403		{object}	httpx.RespostaErro	"primeiroAcessoPendente ou termosPendentes"
//	@Failure		404		{object}	httpx.RespostaErro	"albumNaoEncontrado"
//	@Failure		422		{object}	httpx.RespostaErro	"validacao: albumMbid (obrigatorio), ouvidaEm (obrigatorio, dataNoFuturo, foraDoIntervalo), nota (obrigatorio, foraDoIntervalo), comentario (muitoLongo, caractereInvalido)"
//	@Failure		429		{object}	httpx.RespostaErro	"limiteRequisicoes"
//	@Failure		503		{object}	httpx.RespostaErro	"catalogoIndisponivel"
//	@Router			/escutas [post]
func (h *Handler) registrar(c *gin.Context) {
	var n NovaEscuta
	if !httpx.LerJSON(c, &n) {
		return
	}
	e, err := h.svc.Registrar(c.Request.Context(), httpx.AtorDe(c), n)
	if err != nil {
		h.responderErro(c, err)
		return
	}
	c.JSON(http.StatusCreated, e)
}

// alterar
//
//	@Summary		Altera uma escuta minha
//	@Description	Só os campos presentes mudam. comentario null (ou vazio) limpa o comentário; ouvidaEm e nota não podem ser null. Escuta de outra pessoa responde 404, igual a uma que não existe.
//	@Tags			escutas
//	@Security		Bearer
//	@Accept			json
//	@Produce		json
//	@Param			id		path		string			true	"Id da escuta"	format(uuid)
//	@Param			corpo	body		AlteracaoEscuta	true	"Campos que mudam"
//	@Success		200		{object}	Escuta
//	@Failure		400		{object}	httpx.RespostaErro	"requisicaoInvalida"
//	@Failure		401		{object}	httpx.RespostaErro	"naoAutenticado"
//	@Failure		403		{object}	httpx.RespostaErro	"primeiroAcessoPendente ou termosPendentes"
//	@Failure		404		{object}	httpx.RespostaErro	"escutaNaoEncontrada"
//	@Failure		422		{object}	httpx.RespostaErro	"validacao: ouvidaEm (obrigatorio, dataNoFuturo, foraDoIntervalo), nota (obrigatorio, foraDoIntervalo), comentario (muitoLongo, caractereInvalido)"
//	@Failure		429		{object}	httpx.RespostaErro	"limiteRequisicoes"
//	@Router			/escutas/{id} [patch]
func (h *Handler) alterar(c *gin.Context) {
	var alt AlteracaoEscuta
	if !httpx.LerJSON(c, &alt) {
		return
	}
	e, err := h.svc.Alterar(c.Request.Context(), httpx.AtorDe(c), c.Param("id"), alt)
	if err != nil {
		h.responderErro(c, err)
		return
	}
	c.JSON(http.StatusOK, e)
}

// excluir
//
//	@Summary		Exclui uma escuta minha
//	@Description	Escuta de outra pessoa responde 404, igual a uma que não existe.
//	@Tags			escutas
//	@Security		Bearer
//	@Param			id	path	string	true	"Id da escuta"	format(uuid)
//	@Success		204
//	@Failure		401	{object}	httpx.RespostaErro	"naoAutenticado"
//	@Failure		403	{object}	httpx.RespostaErro	"primeiroAcessoPendente ou termosPendentes"
//	@Failure		404	{object}	httpx.RespostaErro	"escutaNaoEncontrada"
//	@Failure		429	{object}	httpx.RespostaErro	"limiteRequisicoes"
//	@Router			/escutas/{id} [delete]
func (h *Handler) excluir(c *gin.Context) {
	if err := h.svc.Excluir(c.Request.Context(), httpx.AtorDe(c), c.Param("id")); err != nil {
		h.responderErro(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

// diario
//
//	@Summary		Meu diário
//	@Description	Minhas escutas da mais recente para a mais antiga (por data da escuta). Para a próxima página, mande o proximoCursor da anterior em cursor; null quer dizer que acabou.
//	@Tags			minha-conta
//	@Security		Bearer
//	@Produce		json
//	@Param			cursor	query		string	false	"proximoCursor da página anterior"
//	@Param			limite	query		int		false	"Escutas por página"	minimum(1)	maximum(50)	default(20)
//	@Success		200		{object}	PaginaEscutas
//	@Failure		400		{object}	httpx.RespostaErro	"requisicaoInvalida (cursor adulterado)"
//	@Failure		401		{object}	httpx.RespostaErro	"naoAutenticado"
//	@Failure		403		{object}	httpx.RespostaErro	"primeiroAcessoPendente ou termosPendentes"
//	@Failure		422		{object}	httpx.RespostaErro	"validacao: limite (foraDoIntervalo)"
//	@Router			/minha-conta/escutas [get]
func (h *Handler) diario(c *gin.Context) {
	p, err := h.svc.Diario(c.Request.Context(), httpx.AtorDe(c), c.Query("cursor"), c.Query("limite"))
	if err != nil {
		h.responderErro(c, err)
		return
	}
	c.JSON(http.StatusOK, p)
}

// doAlbum
//
//	@Summary		Minhas escutas de um álbum
//	@Description	Da mais recente para a mais antiga, com a nota atual (a da escuta mais recente). Sem escuta, notaAtual é null e a lista vem vazia. Não chama o MusicBrainz.
//	@Tags			albuns
//	@Security		Bearer
//	@Produce		json
//	@Param			mbid	path		string	true	"MBID do release group"	format(uuid)
//	@Success		200		{object}	NoAlbum
//	@Failure		401		{object}	httpx.RespostaErro	"naoAutenticado"
//	@Failure		403		{object}	httpx.RespostaErro	"primeiroAcessoPendente ou termosPendentes"
//	@Failure		404		{object}	httpx.RespostaErro	"albumNaoEncontrado (MBID mal formado)"
//	@Router			/albuns/{mbid}/minhas-escutas [get]
func (h *Handler) doAlbum(c *gin.Context) {
	r, err := h.svc.DoAlbum(c.Request.Context(), httpx.AtorDe(c), c.Param("mbid"))
	if err != nil {
		h.responderErro(c, err)
		return
	}
	c.JSON(http.StatusOK, r)
}

func (h *Handler) responderErro(c *gin.Context, err error) {
	var campos validacao.Erros
	switch {
	case errors.As(err, &campos):
		httpx.AbortarComErro(c, http.StatusUnprocessableEntity, httpx.ErroValidacao(campos))
	case errors.Is(err, errEscutaNaoEncontrada):
		httpx.AbortarComErro(c, http.StatusNotFound, httpx.Erro{
			Codigo:   "escutaNaoEncontrada",
			Mensagem: "Escuta não encontrada.",
		})
	case errors.Is(err, errCursorInvalido):
		httpx.AbortarComErro(c, http.StatusBadRequest, httpx.ErroRequisicaoInvalida)
	case errors.Is(err, catalogo.ErrAlbumNaoEncontrado):
		httpx.AbortarComErro(c, http.StatusNotFound, httpx.Erro{
			Codigo:   "albumNaoEncontrado",
			Mensagem: "Álbum não encontrado.",
		})
	case errors.Is(err, catalogo.ErrCatalogoIndisponivel):
		h.log.WarnContext(c.Request.Context(), "catálogo indisponível",
			slog.String("requestId", c.GetString("requestId")), slog.Any("erro", err))
		httpx.AbortarComErro(c, http.StatusServiceUnavailable, httpx.Erro{
			Codigo:   "catalogoIndisponivel",
			Mensagem: "O catálogo de álbuns está fora do ar. Tente de novo em instantes.",
		})
	case errors.Is(err, context.Canceled):
		// O site desistiu da request e ninguém vai ler a resposta. 499 é a convenção do nginx
		// para "o cliente fechou a conexão".
		c.AbortWithStatus(499)
	default:
		h.log.ErrorContext(c.Request.Context(), "erro interno",
			slog.String("requestId", c.GetString("requestId")), slog.Any("erro", err))
		httpx.AbortarComErro(c, http.StatusInternalServerError, httpx.ErroInterno)
	}
}
