package httpx

import (
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	"github.com/marlonseben1/sonora-api/internal/platform/ator"
	"github.com/marlonseben1/sonora-api/internal/platform/token"
)

const chaveAtor = "ator"

// ErroNaoAutenticado é a resposta para request sem access token ou com token inválido ou
// expirado. Ao receber esse código, o site tenta o refresh e repete a request.
var ErroNaoAutenticado = Erro{
	Codigo:   "naoAutenticado",
	Mensagem: "Faça login para continuar.",
}

// Autenticar exige "Authorization: Bearer <access token>" e guarda o Ator da request,
// lido depois com AtorDe. Respostas de rota logada não ficam em cache nenhum.
func Autenticar(tokens *token.Assinador) gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Header("Cache-Control", "no-store")

		bruto, ok := strings.CutPrefix(c.GetHeader("Authorization"), "Bearer ")
		if !ok {
			AbortarComErro(c, http.StatusUnauthorized, ErroNaoAutenticado)
			return
		}
		a, err := tokens.Validar(bruto)
		if err != nil {
			AbortarComErro(c, http.StatusUnauthorized, ErroNaoAutenticado)
			return
		}
		c.Set(chaveAtor, a)
		c.Next()
	}
}

// AtorDe devolve quem está chamando. Só pode ser usado em rota que passou por Autenticar.
func AtorDe(c *gin.Context) ator.Ator {
	return c.MustGet(chaveAtor).(ator.Ator)
}
