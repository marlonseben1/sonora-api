package auth

import (
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"strings"
	"time"
)

// cookieLogin guarda, entre a ida ao Google e o retorno, o que só este navegador pode saber.
// É assinado (HMAC) e não criptografado: o conteúdo não é segredo para a própria pessoa,
// mas ninguém consegue forjar ou alterar o cookie sem a COOKIE_SECRET.
type cookieLogin struct {
	State      string `json:"s"`
	Verifier   string `json:"v"`
	VoltarPara string `json:"p,omitempty"`
	ExpiraEm   int64  `json:"e"` // unix, em segundos
}

// duracaoCookieLogin é o tempo que a pessoa tem para escolher a conta no Google.
const duracaoCookieLogin = 10 * time.Minute

var errCookieLoginInvalido = errors.New("cookie de login inválido ou expirado")

func assinarCookieLogin(c cookieLogin, chave []byte) (string, error) {
	j, err := json.Marshal(c)
	if err != nil {
		return "", err
	}
	corpo := base64.RawURLEncoding.EncodeToString(j)
	return corpo + "." + base64.RawURLEncoding.EncodeToString(hmacDe(corpo, chave)), nil
}

func lerCookieLogin(valor string, chave []byte, agora time.Time) (cookieLogin, error) {
	corpo, assinatura, ok := strings.Cut(valor, ".")
	if !ok {
		return cookieLogin{}, errCookieLoginInvalido
	}
	recebida, err := base64.RawURLEncoding.DecodeString(assinatura)
	if err != nil || !hmac.Equal(recebida, hmacDe(corpo, chave)) {
		return cookieLogin{}, errCookieLoginInvalido
	}
	j, err := base64.RawURLEncoding.DecodeString(corpo)
	if err != nil {
		return cookieLogin{}, errCookieLoginInvalido
	}
	var c cookieLogin
	if err := json.Unmarshal(j, &c); err != nil || agora.Unix() > c.ExpiraEm {
		return cookieLogin{}, errCookieLoginInvalido
	}
	return c, nil
}

func hmacDe(corpo string, chave []byte) []byte {
	m := hmac.New(sha256.New, chave)
	m.Write([]byte(corpo))
	return m.Sum(nil)
}

// mesmoState compara em tempo constante, para o tempo de resposta não revelar o state.
func mesmoState(a, b string) bool {
	return subtle.ConstantTimeCompare([]byte(a), []byte(b)) == 1
}
