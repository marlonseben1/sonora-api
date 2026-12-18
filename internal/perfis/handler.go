package perfis

import (
	"errors"
	"log/slog"
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/marlonseben1/sonora-api/internal/escutas"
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

// perfil
//
//	@Summary		Perfil de uma pessoa
//	@Description	Cabeçalho, top 4 (em ordem, sem buracos), estatísticas e as 8 escutas mais recentes. Nunca traz e-mail. Maiúsculas no nome de usuário são ignoradas. ehVoce é true no próprio perfil.
//	@Tags			perfis
//	@Security		Bearer
//	@Produce		json
//	@Param			nomeUsuario	path		string	true	"Nome de usuário"
//	@Success		200			{object}	Perfil
//	@Failure		401			{object}	httpx.RespostaErro	"naoAutenticado"
//	@Failure		403			{object}	httpx.RespostaErro	"primeiroAcessoPendente ou termosPendentes"
//	@Failure		404			{object}	httpx.RespostaErro	"perfilNaoEncontrado (nome que ninguém usa ou conta em exclusão)"
//	@Failure		429			{object}	httpx.RespostaErro	"limiteRequisicoes"
//	@Router			/perfis/{nomeUsuario} [get]
func (h *Handler) perfil(c *gin.Context) {
	p, err := h.svc.Perfil(c.Request.Context(), httpx.AtorDe(c), c.Param("nomeUsuario"))
	if err != nil {
		h.responderErro(c, err)
		return
	}
	c.JSON(http.StatusOK, p)
}

// diario
//
//	@Summary		Diário de uma pessoa
//	@Description	As escutas dela da mais recente para a mais antiga, só leitura, com as mesmas páginas do meu diário: para a próxima, mande o proximoCursor da anterior em cursor; null quer dizer que acabou.
//	@Tags			perfis
//	@Security		Bearer
//	@Produce		json
//	@Param			nomeUsuario	path		string	true	"Nome de usuário"
//	@Param			cursor		query		string	false	"proximoCursor da página anterior"
//	@Param			limite		query		int		false	"Escutas por página"	minimum(1)	maximum(50)	default(20)
//	@Success		200			{object}	escutas.PaginaEscutas
//	@Failure		400			{object}	httpx.RespostaErro	"requisicaoInvalida (cursor adulterado)"
//	@Failure		401			{object}	httpx.RespostaErro	"naoAutenticado"
//	@Failure		403			{object}	httpx.RespostaErro	"primeiroAcessoPendente ou termosPendentes"
//	@Failure		404			{object}	httpx.RespostaErro	"perfilNaoEncontrado"
//	@Failure		422			{object}	httpx.RespostaErro	"validacao: limite (foraDoIntervalo)"
//	@Failure		429			{object}	httpx.RespostaErro	"limiteRequisicoes"
//	@Router			/perfis/{nomeUsuario}/escutas [get]
func (h *Handler) diario(c *gin.Context) {
	p, err := h.svc.Diario(c.Request.Context(), httpx.AtorDe(c), c.Param("nomeUsuario"), c.Query("cursor"), c.Query("limite"))
	if err != nil {
		h.responderErro(c, err)
		return
	}
	c.JSON(http.StatusOK, p)
}

func (h *Handler) responderErro(c *gin.Context, err error) {
	var campos validacao.Erros
	switch {
	case errors.As(err, &campos):
		httpx.AbortarComErro(c, http.StatusUnprocessableEntity, httpx.ErroValidacao(campos))
	case errors.Is(err, errPerfilNaoEncontrado):
		httpx.AbortarComErro(c, http.StatusNotFound, httpx.Erro{
			Codigo:   "perfilNaoEncontrado",
			Mensagem: "Perfil não encontrado.",
		})
	case errors.Is(err, escutas.ErrCursorInvalido):
		httpx.AbortarComErro(c, http.StatusBadRequest, httpx.ErroRequisicaoInvalida)
	default:
		h.log.ErrorContext(c.Request.Context(), "erro interno",
			slog.String("requestId", c.GetString("requestId")), slog.Any("erro", err))
		httpx.AbortarComErro(c, http.StatusInternalServerError, httpx.ErroInterno)
	}
}
