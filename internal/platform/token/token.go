// Package token assina e valida o access token (JWT HS256). Só esta API emite e confere o
// token, por isso uma chave simétrica basta.
package token

import (
	"errors"
	"fmt"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"

	"github.com/marlonseben1/sonora-api/internal/platform/ator"
)

// Duracao é a vida do access token. Curta porque ele não é conferido no banco: uma sessão
// revogada continua aceita até o token dela expirar.
const Duracao = 15 * time.Minute

const emissor = "sonora-api"

// ErrInvalido cobre token malformado, com assinatura errada ou expirado.
var ErrInvalido = errors.New("token inválido")

type claims struct {
	SessaoID string `json:"sid"`
	jwt.RegisteredClaims
}

// Assinador emite e valida access tokens com a mesma chave.
type Assinador struct {
	chave []byte
}

// New cria um Assinador com a chave de JWT_SECRET.
func New(chave []byte) *Assinador {
	return &Assinador{chave: chave}
}

// Emitir cria um access token para a sessão do ator, válido por Duracao a partir de agora.
func (a *Assinador) Emitir(at ator.Ator, agora time.Time) (string, time.Time, error) {
	expira := agora.Add(Duracao)
	t := jwt.NewWithClaims(jwt.SigningMethodHS256, claims{
		SessaoID: at.SessaoID.String(),
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer:    emissor,
			Subject:   at.UsuarioID.String(),
			IssuedAt:  jwt.NewNumericDate(agora),
			ExpiresAt: jwt.NewNumericDate(expira),
		},
	})
	assinado, err := t.SignedString(a.chave)
	if err != nil {
		return "", time.Time{}, fmt.Errorf("assinar access token: %w", err)
	}
	return assinado, expira, nil
}

// Validar confere assinatura, emissor e validade e devolve o ator do token.
func (a *Assinador) Validar(bruto string) (ator.Ator, error) {
	var c claims
	_, err := jwt.ParseWithClaims(bruto, &c, func(*jwt.Token) (any, error) { return a.chave, nil },
		// Fixar o algoritmo impede um token com "alg: none" ou outro algoritmo de passar.
		jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}),
		jwt.WithIssuer(emissor),
		jwt.WithExpirationRequired(),
	)
	if err != nil {
		return ator.Ator{}, ErrInvalido
	}

	usuarioID, err := uuid.Parse(c.Subject)
	if err != nil {
		return ator.Ator{}, ErrInvalido
	}
	sessaoID, err := uuid.Parse(c.SessaoID)
	if err != nil {
		return ator.Ator{}, ErrInvalido
	}
	return ator.Ator{UsuarioID: usuarioID, SessaoID: sessaoID}, nil
}
