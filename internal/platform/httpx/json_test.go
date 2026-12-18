package httpx

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

// LerJSON é a barreira de entrada de todo corpo de request, por isso ganha teste próprio
// mesmo não sendo service.
func TestLerJSON(t *testing.T) {
	gin.SetMode(gin.TestMode)
	type corpo struct {
		Nome string `json:"nome"`
	}
	casos := map[string]struct {
		corpo  string
		aceita bool
	}{
		"objeto certo":            {`{"nome":"ana"}`, true},
		"campo desconhecido":      {`{"nome":"ana","usuarioId":"outro"}`, false},
		"tipo errado":             {`{"nome":123}`, false},
		"JSON malformado":         {`{"nome":`, false},
		"corpo vazio":             {``, false},
		"dois objetos":            {`{"nome":"ana"}{"nome":"bia"}`, false},
		"lixo depois do objeto":   {`{"nome":"ana"} x`, false},
		"acima de 64 KB":          {`{"nome":"` + strings.Repeat("a", tamanhoMaxCorpo) + `"}`, false},
		"espaço depois do objeto": {"{\"nome\":\"ana\"}\n", true},
	}
	for nome, c := range casos {
		t.Run(nome, func(t *testing.T) {
			w := httptest.NewRecorder()
			ctx, _ := gin.CreateTestContext(w)
			ctx.Request = httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/", strings.NewReader(c.corpo))

			var destino corpo
			aceitou := LerJSON(ctx, &destino)

			if aceitou != c.aceita {
				t.Fatalf("LerJSON aceitou = %v, esperava %v", aceitou, c.aceita)
			}
			if !c.aceita {
				if w.Code != http.StatusBadRequest || !strings.Contains(w.Body.String(), `"requisicaoInvalida"`) {
					t.Errorf("resposta %d %s, esperava 400 requisicaoInvalida", w.Code, w.Body.String())
				}
			} else if destino.Nome != "ana" {
				t.Errorf("leu nome %q, esperava %q", destino.Nome, "ana")
			}
		})
	}
}
