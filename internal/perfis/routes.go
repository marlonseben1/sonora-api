package perfis

import (
	"github.com/gin-gonic/gin"

	"github.com/marlonseben1/sonora-api/internal/platform/httpx"
)

// Rotas registra /perfis no grupo /v1. Exigem o access token e o cadastro completo. Um limite
// só para as duas rotas, antes do exigirCadastro para a request barrada não gastar a consulta
// ao banco.
func Rotas(v1 *gin.RouterGroup, h *Handler, autenticar, exigirCadastro gin.HandlerFunc) {
	g := v1.Group("/perfis", autenticar, httpx.LimitarPorUsuario(120), exigirCadastro)
	g.GET("/:nomeUsuario", h.perfil)
	g.GET("/:nomeUsuario/escutas", h.diario)
}
