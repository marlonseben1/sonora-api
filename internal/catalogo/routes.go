package catalogo

import (
	"github.com/gin-gonic/gin"

	"github.com/marlonseben1/sonora-api/internal/platform/httpx"
)

// Rotas registra /albuns no grupo /v1. Exigem o access token e o cadastro completo
// (exigirCadastro vem de usuarios, que este pacote não pode importar). O limite vem antes
// do exigirCadastro para a request barrada não gastar a consulta ao banco.
func Rotas(v1 *gin.RouterGroup, h *Handler, autenticar, exigirCadastro gin.HandlerFunc) {
	g := v1.Group("/albuns", autenticar)
	g.GET("/busca", httpx.LimitarPorUsuario(30), exigirCadastro, h.buscar)
	g.GET("/:mbid", httpx.LimitarPorUsuario(60), exigirCadastro, h.detalhe)
	// Limite alto: uma tela de diário pede várias capas, e o cache do navegador absorve as
	// repetidas.
	g.GET("/:mbid/capa/:tamanho", httpx.LimitarPorUsuario(600), exigirCadastro, h.capa)
}
