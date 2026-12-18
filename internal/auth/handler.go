package auth

import (
	"errors"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/marlonseben1/sonora-api/internal/platform/httpx"
)

const (
	nomeCookieRefresh = "sonora_rt"
	nomeCookieLogin   = "sonora_login"

	// O refresh só viaja nas rotas de /v1/auth; as outras usam o access token.
	caminhoCookieRefresh = "/v1/auth"
	caminhoCookieLogin   = "/v1/auth/google"
)

// Códigos que o site recebe em /entrar?erro= quando o login falha. Google cancelado pela
// pessoa volta sem código.
const (
	erroLoginExpirado      = "loginExpirado"
	erroEmailNaoVerificado = "emailNaoVerificado"
	erroLoginInterno       = "erroInterno"
)

var erroSessaoRevogada = httpx.Erro{
	Codigo:   "sessaoRevogada",
	Mensagem: "Sua sessão terminou. Entre de novo.",
}

// Handler traduz HTTP para o Service.
type Handler struct {
	svc          *Service
	log          *slog.Logger
	siteURL      string
	chaveCookie  []byte
	cookieSeguro bool
}

// NewHandler cria o Handler. Os cookies só levam Secure com a API em HTTPS: em dev, alguns
// navegadores descartam cookie Secure vindo de http://localhost.
func NewHandler(svc *Service, log *slog.Logger, apiURL, siteURL string, chaveCookie []byte) *Handler {
	return &Handler{
		svc:          svc,
		log:          log,
		siteURL:      siteURL,
		chaveCookie:  chaveCookie,
		cookieSeguro: strings.HasPrefix(apiURL, "https://"),
	}
}

// iniciar
//
//	@Summary		Começa o login com Google
//	@Description	Guarda state e PKCE num cookie curto assinado e redireciona para o Google. Navegação do navegador, não fetch.
//	@Tags			auth
//	@Param			voltarPara	query	string	false	"Caminho do site para voltar depois do login (só caminho relativo, como /diario)"
//	@Success		302
//	@Failure		429	{object}	httpx.RespostaErro	"limiteRequisicoes"
//	@Router			/auth/google/iniciar [get]
func (h *Handler) iniciar(c *gin.Context) {
	inicio := h.svc.IniciarLogin()
	valor, err := assinarCookieLogin(cookieLogin{
		State:      inicio.State,
		Verifier:   inicio.Verifier,
		VoltarPara: caminhoSeguro(c.Query("voltarPara")),
		ExpiraEm:   time.Now().Add(duracaoCookieLogin).Unix(),
	}, h.chaveCookie)
	if err != nil {
		h.erroInterno(c, err)
		return
	}

	// Lax, e não Strict: a volta do Google é uma navegação vinda de outro site, e um cookie
	// Strict não seria enviado nela.
	http.SetCookie(c.Writer, &http.Cookie{ //nolint:gosec // Secure segue cookieSeguro: só fica falso com a API em http, em dev
		Name:     nomeCookieLogin,
		Value:    valor,
		Path:     caminhoCookieLogin,
		MaxAge:   int(duracaoCookieLogin.Seconds()),
		HttpOnly: true,
		Secure:   h.cookieSeguro,
		SameSite: http.SameSiteLaxMode,
	})
	c.Header("Cache-Control", "no-store")
	c.Redirect(http.StatusFound, inicio.URL)
}

// retorno
//
//	@Summary		Volta do Google
//	@Description	Confere o state, troca o code, abre a sessão, grava o cookie sonora_rt e redireciona para SITE_URL/entrar/concluido ou /primeiro-acesso (com ?voltarPara=). Em falha, redireciona para SITE_URL/entrar?erro=loginExpirado|emailNaoVerificado|erroInterno; Google cancelado volta para /entrar sem erro.
//	@Tags			auth
//	@Param			code	query	string	false	"Code do Google"
//	@Param			state	query	string	false	"State gerado no início"
//	@Param			error	query	string	false	"Erro do Google (access_denied quando a pessoa cancela)"
//	@Success		302
//	@Failure		429	{object}	httpx.RespostaErro	"limiteRequisicoes"
//	@Router			/auth/google/retorno [get]
func (h *Handler) retorno(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	// A URL do retorno tem o code: não vaza no Referer da próxima página.
	c.Header("Referrer-Policy", "no-referrer")

	valor, _ := c.Cookie(nomeCookieLogin)
	// O cookie só serve para uma tentativa.
	http.SetCookie(c.Writer, &http.Cookie{ //nolint:gosec // Secure segue cookieSeguro: só fica falso com a API em http, em dev
		Name: nomeCookieLogin, Path: caminhoCookieLogin, MaxAge: -1,
		HttpOnly: true, Secure: h.cookieSeguro, SameSite: http.SameSiteLaxMode,
	})

	switch erroGoogle := c.Query("error"); erroGoogle {
	case "":
	case "access_denied":
		h.redirecionarSite(c, "/entrar", nil)
		return
	default:
		h.log.WarnContext(c.Request.Context(), "google devolveu erro no retorno",
			slog.String("requestId", c.GetString("requestId")), slog.String("erroGoogle", erroGoogle))
		h.falharLogin(c, erroLoginInterno)
		return
	}

	login, err := lerCookieLogin(valor, h.chaveCookie, time.Now())
	if err != nil || c.Query("code") == "" || !mesmoState(c.Query("state"), login.State) {
		h.falharLogin(c, erroLoginExpirado)
		return
	}

	entrada, err := h.svc.Entrar(c.Request.Context(), c.Query("code"), login.Verifier, c.Request.UserAgent())
	switch {
	case errors.Is(err, ErrLoginExpirado):
		h.falharLogin(c, erroLoginExpirado)
		return
	case errors.Is(err, ErrEmailNaoVerificado):
		h.falharLogin(c, erroEmailNaoVerificado)
		return
	case err != nil:
		h.log.ErrorContext(c.Request.Context(), "login com Google falhou",
			slog.String("requestId", c.GetString("requestId")), slog.Any("erro", err))
		h.falharLogin(c, erroLoginInterno)
		return
	}

	h.gravarRefresh(c, entrada.Refresh, entrada.ExpiraEm)
	destino := "/entrar/concluido"
	if entrada.PrimeiroAcessoPendente {
		destino = "/primeiro-acesso"
	}
	var query url.Values
	if login.VoltarPara != "" {
		query = url.Values{"voltarPara": {login.VoltarPara}}
	}
	h.redirecionarSite(c, destino, query)
}

type respostaRenovar struct {
	AccessToken string    `json:"accessToken"`
	ExpiraEm    time.Time `json:"expiraEm"`
} //	@name	RespostaRenovar

// renovar
//
//	@Summary		Renova a sessão
//	@Description	Usa o cookie sonora_rt, grava um refresh novo no cookie e devolve um access token de 15 minutos. Refresh já usado revoga a sessão inteira.
//	@Tags			auth
//	@Produce		json
//	@Success		200	{object}	respostaRenovar
//	@Failure		401	{object}	httpx.RespostaErro	"sessaoRevogada"
//	@Failure		403	{object}	httpx.RespostaErro	"origemNaoPermitida"
//	@Failure		429	{object}	httpx.RespostaErro	"limiteRequisicoes"
//	@Router			/auth/refresh [post]
func (h *Handler) renovar(c *gin.Context) {
	c.Header("Cache-Control", "no-store")

	refresh, err := c.Cookie(nomeCookieRefresh)
	if err != nil || refresh == "" {
		httpx.AbortarComErro(c, http.StatusUnauthorized, erroSessaoRevogada)
		return
	}

	r, err := h.svc.Renovar(c.Request.Context(), refresh)
	if errors.Is(err, ErrSessaoRevogada) {
		h.apagarRefresh(c)
		httpx.AbortarComErro(c, http.StatusUnauthorized, erroSessaoRevogada)
		return
	}
	if err != nil {
		h.erroInterno(c, err)
		return
	}

	h.gravarRefresh(c, r.Refresh, r.RefreshExpiraEm)
	c.JSON(http.StatusOK, respostaRenovar{AccessToken: r.AccessToken, ExpiraEm: r.AccessExpiraEm})
}

// sair
//
//	@Summary	Sai deste dispositivo
//	@Tags		auth
//	@Success	204
//	@Failure	403	{object}	httpx.RespostaErro	"origemNaoPermitida"
//	@Router		/auth/sair [post]
func (h *Handler) sair(c *gin.Context) {
	if refresh, err := c.Cookie(nomeCookieRefresh); err == nil && refresh != "" {
		if err := h.svc.Sair(c.Request.Context(), refresh); err != nil {
			h.erroInterno(c, err)
			return
		}
	}
	h.apagarRefresh(c)
	c.Status(http.StatusNoContent)
}

// sairDeTodos
//
//	@Summary	Sai de todos os dispositivos
//	@Description	Revoga todas as sessões. Os access tokens já emitidos continuam valendo até expirar (no máximo 15 minutos).
//	@Tags		auth
//	@Security	Bearer
//	@Success	204
//	@Failure	401	{object}	httpx.RespostaErro	"naoAutenticado"
//	@Router		/auth/sair-de-todos [post]
func (h *Handler) sairDeTodos(c *gin.Context) {
	if err := h.svc.SairDeTodos(c.Request.Context(), httpx.AtorDe(c)); err != nil {
		h.erroInterno(c, err)
		return
	}
	h.apagarRefresh(c)
	c.Status(http.StatusNoContent)
}

func (h *Handler) gravarRefresh(c *gin.Context, refresh string, expira time.Time) {
	http.SetCookie(c.Writer, &http.Cookie{ //nolint:gosec // Secure segue cookieSeguro: só fica falso com a API em http, em dev
		Name:     nomeCookieRefresh,
		Value:    refresh,
		Path:     caminhoCookieRefresh,
		Expires:  expira,
		HttpOnly: true,
		Secure:   h.cookieSeguro,
		SameSite: http.SameSiteStrictMode,
	})
}

func (h *Handler) apagarRefresh(c *gin.Context) {
	http.SetCookie(c.Writer, &http.Cookie{ //nolint:gosec // Secure segue cookieSeguro: só fica falso com a API em http, em dev
		Name:     nomeCookieRefresh,
		Path:     caminhoCookieRefresh,
		MaxAge:   -1,
		HttpOnly: true,
		Secure:   h.cookieSeguro,
		SameSite: http.SameSiteStrictMode,
	})
}

func (h *Handler) falharLogin(c *gin.Context, codigo string) {
	h.redirecionarSite(c, "/entrar", url.Values{"erro": {codigo}})
}

func (h *Handler) redirecionarSite(c *gin.Context, caminho string, query url.Values) {
	destino := h.siteURL + caminho
	if len(query) > 0 {
		destino += "?" + query.Encode()
	}
	c.Redirect(http.StatusFound, destino)
}

func (h *Handler) erroInterno(c *gin.Context, err error) {
	h.log.ErrorContext(c.Request.Context(), "erro interno",
		slog.String("requestId", c.GetString("requestId")), slog.Any("erro", err))
	httpx.AbortarComErro(c, http.StatusInternalServerError, httpx.ErroInterno)
}

// caminhoSeguro aceita só caminho relativo do site (/diario, /@ana?aba=top4). Qualquer coisa
// que possa levar a outro site (https://…, //outro.site, /\outro.site) vira "", e o login
// volta para a página padrão. Sem isso, a API viraria um redirecionador aberto.
func caminhoSeguro(voltarPara string) string {
	if len(voltarPara) > 512 || !strings.HasPrefix(voltarPara, "/") ||
		strings.HasPrefix(voltarPara, "//") || strings.ContainsAny(voltarPara, "\\\r\n\t") {
		return ""
	}
	u, err := url.Parse(voltarPara)
	if err != nil || u.Scheme != "" || u.Host != "" {
		return ""
	}
	return voltarPara
}
