package usuarios

import "github.com/gin-gonic/gin"

// Rotas registra /minha-conta no grupo /v1. Todas exigem o access token, mas não exigem o
// primeiro acesso concluído nem os termos em dia: são elas que resolvem essas pendências.
func Rotas(v1 *gin.RouterGroup, h *Handler, autenticar gin.HandlerFunc) {
	g := v1.Group("/minha-conta", autenticar)
	g.GET("", h.minhaConta)
	g.POST("/primeiro-acesso", h.concluirPrimeiroAcesso)
	g.GET("/nome-usuario-disponivel", h.nomeUsuarioDisponivel)
	g.POST("/aceites", h.aceitarTermos)
}
