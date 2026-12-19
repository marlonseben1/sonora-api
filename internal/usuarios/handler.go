package usuarios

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

// favoritos
//
//	@Summary		Meu top 4
//	@Description	Os álbuns favoritos em ordem: o primeiro da lista é o 1º lugar. Lista com menos de 4 quer dizer que as últimas posições estão vazias.
//	@Tags			minha-conta
//	@Security		Bearer
//	@Produce		json
//	@Success		200	{object}	Favoritos
//	@Failure		401	{object}	httpx.RespostaErro	"naoAutenticado"
//	@Failure		403	{object}	httpx.RespostaErro	"primeiroAcessoPendente ou termosPendentes"
//	@Router			/minha-conta/favoritos [get]
func (h *Handler) favoritos(c *gin.Context) {
	f, err := h.svc.Favoritos(c.Request.Context(), httpx.AtorDe(c))
	if err != nil {
		h.responderErro(c, err)
		return
	}
	c.JSON(http.StatusOK, f)
}

// salvarFavoritos
//
//	@Summary		Salva o top 4
//	@Description	Substitui o top 4 inteiro pelos álbuns enviados, até 4, na ordem do top. Lista vazia limpa o top 4. Os álbuns sem cópia local são copiados do MusicBrainz antes (pode levar alguns segundos). Devolve o top 4 salvo, como o GET.
//	@Tags			minha-conta
//	@Security		Bearer
//	@Accept			json
//	@Produce		json
//	@Param			corpo	body		NovosFavoritos	true	"MBIDs dos álbuns, em ordem"
//	@Success		200		{object}	Favoritos
//	@Failure		400		{object}	httpx.RespostaErro	"requisicaoInvalida (inclui MBID que não é UUID)"
//	@Failure		401		{object}	httpx.RespostaErro	"naoAutenticado"
//	@Failure		403		{object}	httpx.RespostaErro	"primeiroAcessoPendente ou termosPendentes"
//	@Failure		404		{object}	httpx.RespostaErro	"albumNaoEncontrado"
//	@Failure		422		{object}	httpx.RespostaErro	"validacao: albuns (obrigatorio, favoritosDemais, favoritoRepetido)"
//	@Failure		429		{object}	httpx.RespostaErro	"limiteRequisicoes"
//	@Failure		503		{object}	httpx.RespostaErro	"catalogoIndisponivel"
//	@Router			/minha-conta/favoritos [put]
func (h *Handler) salvarFavoritos(c *gin.Context) {
	var n NovosFavoritos
	if !httpx.LerJSON(c, &n) {
		return
	}
	f, err := h.svc.SalvarFavoritos(c.Request.Context(), httpx.AtorDe(c), n)
	if err != nil {
		h.responderErro(c, err)
		return
	}
	c.JSON(http.StatusOK, f)
}

// excluirConta
//
//	@Summary		Exclui a minha conta
//	@Description	Agenda a exclusão para daqui a 7 dias e derruba todas as sessões (o site volta para Entrar). Entrar de novo com o Google nesse tempo cancela a exclusão. Depois dos 7 dias, a conta e tudo o que é dela (escutas, top 4, aceites) são apagados de verdade. confirmacao é o nome de usuário digitado de novo. Termos pendentes não bloqueiam.
//	@Tags			minha-conta
//	@Security		Bearer
//	@Accept			json
//	@Param			corpo	body	ExclusaoConta	true	"Confirmação"
//	@Success		204
//	@Failure		400	{object}	httpx.RespostaErro	"requisicaoInvalida"
//	@Failure		401	{object}	httpx.RespostaErro	"naoAutenticado (inclusive conta que já pediu a exclusão)"
//	@Failure		403	{object}	httpx.RespostaErro	"primeiroAcessoPendente"
//	@Failure		422	{object}	httpx.RespostaErro	"validacao: confirmacao (obrigatorio, confirmacaoIncorreta)"
//	@Failure		429	{object}	httpx.RespostaErro	"limiteRequisicoes"
//	@Router			/minha-conta [delete]
func (h *Handler) excluirConta(c *gin.Context) {
	var e ExclusaoConta
	if !httpx.LerJSON(c, &e) {
		return
	}
	if err := h.svc.ExcluirConta(c.Request.Context(), httpx.AtorDe(c), e); err != nil {
		h.responderErro(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

// exportar
//
//	@Summary		Exporta os meus dados
//	@Description	Um arquivo JSON para baixar com a conta (inclusive o e-mail), os aceites dos termos, o top 4 e todas as escutas. Termos pendentes não bloqueiam. 5 por dia.
//	@Tags			minha-conta
//	@Security		Bearer
//	@Produce		json
//	@Success		200	{object}	Exportacao
//	@Header			200	{string}	Content-Disposition	"attachment, com o arquivo sonora-<nomeUsuario>-<AAAA-MM-DD>.json"
//	@Failure		401	{object}	httpx.RespostaErro	"naoAutenticado"
//	@Failure		403	{object}	httpx.RespostaErro	"primeiroAcessoPendente"
//	@Failure		429	{object}	httpx.RespostaErro	"limiteRequisicoes"
//	@Router			/minha-conta/exportacao [get]
func (h *Handler) exportar(c *gin.Context) {
	x, err := h.svc.Exportar(c.Request.Context(), httpx.AtorDe(c))
	if err != nil {
		h.responderErro(c, err)
		return
	}
	// O nome de usuário só tem a-z, 0-9, _ e ., então vai no nome do arquivo sem escapar.
	arquivo := "sonora-" + x.Conta.NomeUsuario + "-" + x.ExportadoEm.Format("2006-01-02") + ".json"
	c.Header("Content-Disposition", `attachment; filename="`+arquivo+`"`)
	c.Header("Cache-Control", "no-store")
	c.JSON(http.StatusOK, x)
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
// rotas logadas, menos nas de /minha-conta que resolvem essas pendências e no sair de todos
// (derrubar as próprias sessões nunca fica bloqueado).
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
