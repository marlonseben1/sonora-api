package usuarios

import (
	"errors"
	"log/slog"
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/marlonseben1/sonora-api/internal/platform/httpx"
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

// minhaConta
//
//	@Summary		Minha conta
//	@Description	Dados da conta de quem chamou. Enquanto o primeiro acesso está pendente, traz nomeUsuarioSugerido para preencher o campo. termosPendentes lista as versões vigentes ainda não aceitas.
//	@Tags			minha-conta
//	@Security		Bearer
//	@Produce		json
//	@Success		200	{object}	Conta
//	@Failure		401	{object}	httpx.RespostaErro	"naoAutenticado"
//	@Router			/minha-conta [get]
func (h *Handler) minhaConta(c *gin.Context) {
	conta, err := h.svc.MinhaConta(c.Request.Context(), httpx.AtorDe(c))
	if err != nil {
		h.responderErro(c, err)
		return
	}
	c.JSON(http.StatusOK, conta)
}

// concluirPrimeiroAcesso
//
//	@Summary		Conclui o primeiro acesso
//	@Description	Grava nome de usuário, nome de exibição e o aceite das versões vigentes dos termos e da privacidade (as de termosPendentes). declaroIdadeMinima é a pessoa declarando ter 18 anos ou mais. Só funciona uma vez.
//	@Tags			minha-conta
//	@Security		Bearer
//	@Accept			json
//	@Produce		json
//	@Param			corpo	body		PrimeiroAcesso	true	"Escolhas do primeiro acesso"
//	@Success		200		{object}	Conta
//	@Failure		400		{object}	httpx.RespostaErro	"requisicaoInvalida"
//	@Failure		401		{object}	httpx.RespostaErro	"naoAutenticado"
//	@Failure		409		{object}	httpx.RespostaErro	"nomeUsuarioEmUso ou primeiroAcessoJaConcluido"
//	@Failure		422		{object}	httpx.RespostaErro	"validacao: nomeUsuario (obrigatorio, nomeUsuarioInvalido, reservado), nomeExibicao (obrigatorio, muitoLongo, caractereInvalido), aceites (obrigatorio), declaroIdadeMinima (obrigatorio)"
//	@Router			/minha-conta/primeiro-acesso [post]
func (h *Handler) concluirPrimeiroAcesso(c *gin.Context) {
	var p PrimeiroAcesso
	if !httpx.LerJSON(c, &p) {
		return
	}
	conta, err := h.svc.ConcluirPrimeiroAcesso(c.Request.Context(), httpx.AtorDe(c), p)
	if err != nil {
		h.responderErro(c, err)
		return
	}
	c.JSON(http.StatusOK, conta)
}

// nomeUsuarioDisponivel
//
//	@Summary	Confere se um nome de usuário está livre
//	@Tags		minha-conta
//	@Security	Bearer
//	@Produce	json
//	@Param		valor	query		string	true	"Nome de usuário a conferir"
//	@Success	200		{object}	Disponibilidade
//	@Failure	401		{object}	httpx.RespostaErro	"naoAutenticado"
//	@Router		/minha-conta/nome-usuario-disponivel [get]
func (h *Handler) nomeUsuarioDisponivel(c *gin.Context) {
	d, err := h.svc.NomeUsuarioDisponivel(c.Request.Context(), httpx.AtorDe(c), c.Query("valor"))
	if err != nil {
		h.responderErro(c, err)
		return
	}
	c.JSON(http.StatusOK, d)
}

type corpoAceites struct {
	Aceites []Aceite `json:"aceites"`
} //	@name	CorpoAceites

// aceitarTermos
//
//	@Summary		Aceita versões novas dos documentos
//	@Description	Para quem tem termosPendentes (no primeiro acesso, os aceites vão junto no POST /primeiro-acesso). Só aceita as versões vigentes.
//	@Tags			minha-conta
//	@Security		Bearer
//	@Accept			json
//	@Param			corpo	body	corpoAceites	true	"Documentos e versões aceitos"
//	@Success		204
//	@Failure		400	{object}	httpx.RespostaErro	"requisicaoInvalida"
//	@Failure		401	{object}	httpx.RespostaErro	"naoAutenticado"
//	@Failure		422	{object}	httpx.RespostaErro	"validacao: aceites (obrigatorio)"
//	@Router			/minha-conta/aceites [post]
func (h *Handler) aceitarTermos(c *gin.Context) {
	var corpo corpoAceites
	if !httpx.LerJSON(c, &corpo) {
		return
	}
	if err := h.svc.AceitarTermos(c.Request.Context(), httpx.AtorDe(c), corpo.Aceites); err != nil {
		h.responderErro(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

// ExigirCadastroCompleto barra com 403 quem ainda tem pendência em /minha-conta: primeiro
// acesso não concluído ou versão nova dos termos não aceita. Vai depois do Autenticar nas
// rotas logadas, menos nas de /minha-conta (que resolvem essas pendências) e no sair de
// todos (derrubar as próprias sessões nunca fica bloqueado).
func (h *Handler) ExigirCadastroCompleto() gin.HandlerFunc {
	return func(c *gin.Context) {
		if err := h.svc.ConferirCadastro(c.Request.Context(), httpx.AtorDe(c)); err != nil {
			h.responderErro(c, err)
			return
		}
		c.Next()
	}
}

func (h *Handler) responderErro(c *gin.Context, err error) {
	var campos errValidacao
	switch {
	case errors.As(err, &campos):
		httpx.AbortarComErro(c, http.StatusUnprocessableEntity, httpx.Erro{
			Codigo:   "validacao",
			Mensagem: "Confira os campos destacados.",
			Campos:   campos,
		})
	case errors.Is(err, errNomeUsuarioEmUso):
		httpx.AbortarComErro(c, http.StatusConflict, httpx.Erro{
			Codigo:   "nomeUsuarioEmUso",
			Mensagem: "Esse nome de usuário já está em uso.",
		})
	case errors.Is(err, errPrimeiroAcessoJaConcluido):
		httpx.AbortarComErro(c, http.StatusConflict, httpx.Erro{
			Codigo:   "primeiroAcessoJaConcluido",
			Mensagem: "O primeiro acesso já foi concluído.",
		})
	case errors.Is(err, errPrimeiroAcessoPendente):
		httpx.AbortarComErro(c, http.StatusForbidden, httpx.Erro{
			Codigo:   "primeiroAcessoPendente",
			Mensagem: "Conclua o primeiro acesso para continuar.",
		})
	case errors.Is(err, errTermosPendentes):
		httpx.AbortarComErro(c, http.StatusForbidden, httpx.Erro{
			Codigo:   "termosPendentes",
			Mensagem: "Aceite a nova versão dos termos para continuar.",
		})
	case errors.Is(err, errUsuarioNaoEncontrado):
		// Token ainda válido de uma conta que já foi apagada.
		httpx.AbortarComErro(c, http.StatusUnauthorized, httpx.ErroNaoAutenticado)
	default:
		h.log.ErrorContext(c.Request.Context(), "erro interno",
			slog.String("requestId", c.GetString("requestId")), slog.Any("erro", err))
		httpx.AbortarComErro(c, http.StatusInternalServerError, httpx.ErroInterno)
	}
}
