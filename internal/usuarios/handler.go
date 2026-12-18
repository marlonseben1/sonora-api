package usuarios

import (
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

// alterarConta
//
//	@Summary		Edita o perfil
//	@Description	Só os campos enviados mudam (null conta como não enviado). nomeExibicao e nomeUsuario seguem as regras do primeiro acesso. O nome de usuário só troca 30 dias depois da última escolha, contando o primeiro acesso (a data liberada está em nomeUsuarioTrocavelEm no GET); mandar o nome atual não conta como troca. bio tem até 160 caracteres, aceita quebra de linha e vazia limpa a bio.
//	@Tags			minha-conta
//	@Security		Bearer
//	@Accept			json
//	@Produce		json
//	@Param			corpo	body		AlteracaoConta	true	"Campos que mudam"
//	@Success		200		{object}	Conta
//	@Failure		400		{object}	httpx.RespostaErro	"requisicaoInvalida"
//	@Failure		401		{object}	httpx.RespostaErro	"naoAutenticado"
//	@Failure		403		{object}	httpx.RespostaErro	"primeiroAcessoPendente"
//	@Failure		409		{object}	httpx.RespostaErro	"nomeUsuarioEmUso"
//	@Failure		422		{object}	httpx.RespostaErro	"validacao: nomeUsuario (obrigatorio, nomeUsuarioInvalido, reservado, trocaNomeUsuarioCedo), nomeExibicao (obrigatorio, muitoLongo, caractereInvalido), bio (muitoLongo, caractereInvalido)"
//	@Failure		429		{object}	httpx.RespostaErro	"limiteRequisicoes"
//	@Router			/minha-conta [patch]
func (h *Handler) alterarConta(c *gin.Context) {
	var alt AlteracaoConta
	if !httpx.LerJSON(c, &alt) {
		return
	}
	conta, err := h.svc.AlterarConta(c.Request.Context(), httpx.AtorDe(c), alt)
	if err != nil {
		h.responderErro(c, err)
		return
	}
	c.JSON(http.StatusOK, conta)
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
	var campos validacao.Erros
	switch {
	case errors.As(err, &campos):
		httpx.AbortarComErro(c, http.StatusUnprocessableEntity, httpx.ErroValidacao(campos))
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
