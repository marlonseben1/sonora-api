package escutas

import (
	"github.com/gin-gonic/gin"

	"github.com/marlonseben1/sonora-api/internal/platform/httpx"
)

// Rotas registra /escutas, o diário em /minha-conta/escutas e as minhas escutas de um álbum
// em /albuns/{mbid}/minhas-escutas. Todas exigem o access token e o cadastro completo
// (exigirCadastro vem de usuarios, que este pacote não pode importar).
func Rotas(v1 *gin.RouterGroup, h *Handler, autenticar, exigirCadastro gin.HandlerFunc) {
	// Um limite só para as três escritas juntas. Vem antes do exigirCadastro para a request
	// barrada não gastar a consulta ao banco.
	escrita := httpx.LimitarPorUsuario(60)
	g := v1.Group("/escutas", autenticar)
	g.POST("", escrita, exigirCadastro, h.registrar)
	g.PATCH("/:id", escrita, exigirCadastro, h.alterar)
	g.DELETE("/:id", escrita, exigirCadastro, h.excluir)

	v1.GET("/minha-conta/escutas", autenticar, exigirCadastro, h.diario)
	v1.GET("/albuns/:mbid/minhas-escutas", autenticar, exigirCadastro, h.doAlbum)
}
