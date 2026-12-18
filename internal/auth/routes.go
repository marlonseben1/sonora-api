package auth

import (
	"github.com/gin-gonic/gin"

	"github.com/marlonseben1/sonora-api/internal/platform/httpx"
)

// Rotas registra /auth no grupo /v1. autenticar exige o access token; conferirOrigem barra
// as rotas que agem pelo cookie quando a request não vem do site.
func Rotas(v1 *gin.RouterGroup, h *Handler, autenticar, conferirOrigem gin.HandlerFunc) {
	g := v1.Group("/auth")

	// iniciar e retorno dividem o mesmo limite: 10 por minuto por IP.
	google := g.Group("/google", httpx.LimitarPorIP(10))
	google.GET("/iniciar", h.iniciar)
	google.GET("/retorno", h.retorno)

	g.POST("/refresh", httpx.LimitarPorIP(30), conferirOrigem, h.renovar)
	g.POST("/sair", conferirOrigem, h.sair)
	g.POST("/sair-de-todos", autenticar, h.sairDeTodos)
}
