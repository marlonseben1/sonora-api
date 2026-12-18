package usuarios

import (
	"github.com/gin-gonic/gin"

	"github.com/marlonseben1/sonora-api/internal/platform/httpx"
)

// Rotas registra /minha-conta no grupo /v1. Todas exigem o access token, mas não exigem os
// termos em dia, e só o PATCH exige o primeiro acesso concluído (conferido no service): as
// outras são as que resolvem essas pendências.
func Rotas(v1 *gin.RouterGroup, h *Handler, autenticar gin.HandlerFunc) {
	g := v1.Group("/minha-conta", autenticar)
	g.GET("", h.minhaConta)
	g.PATCH("", httpx.LimitarPorUsuario(60), h.alterarConta)
	g.POST("/primeiro-acesso", h.concluirPrimeiroAcesso)
	g.GET("/nome-usuario-disponivel", h.nomeUsuarioDisponivel)
	g.POST("/aceites", h.aceitarTermos)
}
