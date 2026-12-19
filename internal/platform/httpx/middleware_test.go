package httpx

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestHeadersSeguranca(t *testing.T) {
	gin.SetMode(gin.TestMode)
	casos := []struct {
		nome      string
		hsts      bool
		caminho   string
		querHSTS  string
		querCache string
	}{
		{"prod, rota do /v1", true, "/v1/minha-conta", "max-age=31536000", "no-store"},
		{"dev, rota do /v1", false, "/v1/minha-conta", "", "no-store"},
		{"rota que não existe no /v1", false, "/v1/nada", "", "no-store"},
		{"fora do /v1", true, "/healthz", "max-age=31536000", ""},
	}
	for _, caso := range casos {
		t.Run(caso.nome, func(t *testing.T) {
			r := gin.New()
			r.Use(HeadersSeguranca(caso.hsts))
			r.GET("/v1/minha-conta", func(c *gin.Context) { c.Status(http.StatusNoContent) })
			r.GET("/healthz", func(c *gin.Context) { c.Status(http.StatusNoContent) })
			w := httptest.NewRecorder()
			r.ServeHTTP(w, httptest.NewRequestWithContext(t.Context(), http.MethodGet, caso.caminho, nil))

			if got := w.Header().Get("X-Content-Type-Options"); got != "nosniff" {
				t.Errorf("X-Content-Type-Options = %q", got)
			}
			if got := w.Header().Get("Strict-Transport-Security"); got != caso.querHSTS {
				t.Errorf("Strict-Transport-Security = %q, quer %q", got, caso.querHSTS)
			}
			if got := w.Header().Get("Cache-Control"); got != caso.querCache {
				t.Errorf("Cache-Control = %q, quer %q", got, caso.querCache)
			}
		})
	}
}
