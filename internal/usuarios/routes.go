package usuarios

import (
	"github.com/gin-gonic/gin"

	"github.com/marlonseben1/sonora-api/internal/platform/httpx"
)

// Rotas registra /minha-conta no grupo /v1. Todas exigem o access token. As da conta não
// exigem os termos em dia, e só o PATCH exige o primeiro acesso concluído (conferido no
// service): são as que resolvem essas pendências. As do top 4 exigem o cadastro completo,
// como o resto do site.
func Rotas(v1 *gin.RouterGroup, h *Handler, autenticar gin.HandlerFunc) {
	g := v1.Group("/minha-conta", autenticar)
	g.GET("", h.minhaConta)
	g.PATCH("", httpx.LimitarPorUsuario(60), h.alterarConta)
	g.POST("/primeiro-acesso", h.concluirPrimeiroAcesso)
	g.GET("/nome-usuario-disponivel", h.nomeUsuarioDisponivel)
	g.POST("/aceites", h.aceitarTermos)

	// O limite vem antes do cadastro completo para a request barrada não gastar a consulta ao
	// banco.
	exigirCadastro := h.ExigirCadastroCompleto()
	g.GET("/favoritos", exigirCadastro, h.favoritos)
	g.PUT("/favoritos", httpx.LimitarPorUsuario(60), exigirCadastro, h.salvarFavoritos)
}
