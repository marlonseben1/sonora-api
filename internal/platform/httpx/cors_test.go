package httpx

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestCORSExpoeOsHeadersQueOSiteLe(t *testing.T) {
	gin.SetMode(gin.TestMode)
	const site = "http://localhost:5173"
	casos := []struct {
		nome       string
		origem     string
		querExpoe  []string
		querOrigem string
	}{
		{"do site", site, []string{"X-Request-Id", "Retry-After", "Content-Disposition"}, site},
		{"de outra origem", "http://outro.exemplo", nil, ""},
	}
	for _, caso := range casos {
		t.Run(caso.nome, func(t *testing.T) {
			r := gin.New()
			r.Use(CORS(site))
			r.GET("/v1/minha-conta/exportacao", func(c *gin.Context) { c.Status(http.StatusOK) })
			req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/v1/minha-conta/exportacao", nil)
			req.Header.Set("Origin", caso.origem)
			w := httptest.NewRecorder()
			r.ServeHTTP(w, req)

			if got := w.Header().Get("Access-Control-Allow-Origin"); got != caso.querOrigem {
				t.Errorf("Access-Control-Allow-Origin = %q, quer %q", got, caso.querOrigem)
			}
			expostos := w.Header().Get("Access-Control-Expose-Headers")
			if caso.querExpoe == nil && expostos != "" {
				t.Errorf("Access-Control-Expose-Headers = %q, quer vazio", expostos)
			}
			for _, header := range caso.querExpoe {
				if !strings.Contains(expostos, header) {
					t.Errorf("Access-Control-Expose-Headers = %q, sem %s", expostos, header)
				}
			}
		})
	}
}
