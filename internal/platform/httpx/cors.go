package httpx

import (
	"net/http"

	"github.com/gin-gonic/gin"
)

// CORS libera o site (uma origem só) para chamar a API do navegador, com cookie. Request de
// outra origem segue sem os headers de CORS, e o navegador bloqueia a leitura da resposta.
// O preflight (OPTIONS) é respondido aqui mesmo, antes de chegar a qualquer rota.
// Os headers expostos são os que o site lê: o requestId do erro, a espera do rate limit e o nome
// do arquivo da exportação.
func CORS(origemSite string) gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Header("Vary", "Origin")
		if c.GetHeader("Origin") != origemSite {
			c.Next()
			return
		}

		h := c.Writer.Header()
		h.Set("Access-Control-Allow-Origin", origemSite)
		h.Set("Access-Control-Allow-Credentials", "true")
		h.Set("Access-Control-Expose-Headers", "X-Request-Id, Retry-After, Content-Disposition")

		if c.Request.Method == http.MethodOptions && c.GetHeader("Access-Control-Request-Method") != "" {
			h.Set("Access-Control-Allow-Methods", "GET, POST, PUT, PATCH, DELETE")
			h.Set("Access-Control-Allow-Headers", "Authorization, Content-Type, X-Request-Id")
			h.Set("Access-Control-Max-Age", "600")
			c.AbortWithStatus(http.StatusNoContent)
			return
		}
		c.Next()
	}
}

// ConferirOrigem barra as rotas que agem pelo cookie quando a request não vem do site.
// O SameSite=Strict do cookie já cobre os navegadores atuais; esta checagem é a segunda
// barreira contra uma página de fora disparando a rota com o cookie da pessoa.
func ConferirOrigem(origemSite string) gin.HandlerFunc {
	return func(c *gin.Context) {
		if c.GetHeader("Origin") != origemSite {
			AbortarComErro(c, http.StatusForbidden, Erro{
				Codigo:   "origemNaoPermitida",
				Mensagem: "Origem não permitida.",
			})
			return
		}
		c.Next()
	}
}
