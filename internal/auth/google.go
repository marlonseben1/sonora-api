package auth

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
	"golang.org/x/oauth2"
	"golang.org/x/oauth2/endpoints"

	"github.com/marlonseben1/sonora-api/internal/usuarios"
)

const (
	emissorGoogle = "https://accounts.google.com"
	chavesGoogle  = "https://www.googleapis.com/oauth2/v3/certs"
)

// Google fala com o OAuth do Google: monta a URL de login e troca o code pelo ID token.
type Google struct {
	oauth       *oauth2.Config
	verificador *oidc.IDTokenVerifier
}

// NewGoogle não faz nenhuma chamada de rede: as chaves públicas do Google são buscadas (e
// guardadas em cache) no primeiro login. Assim a API sobe mesmo com o Google fora.
func NewGoogle(ctx context.Context, clientID, clientSecret, urlRetorno string) *Google {
	return &Google{
		oauth: &oauth2.Config{
			ClientID:     clientID,
			ClientSecret: clientSecret,
			Endpoint:     endpoints.Google,
			RedirectURL:  urlRetorno,
			Scopes:       []string{oidc.ScopeOpenID, "email", "profile"},
		},
		verificador: oidc.NewVerifier(emissorGoogle, oidc.NewRemoteKeySet(ctx, chavesGoogle),
			&oidc.Config{ClientID: clientID}),
	}
}

// URLDeLogin é para onde o navegador vai para escolher a conta Google.
func (g *Google) URLDeLogin(state, verifier string) string {
	return g.oauth.AuthCodeURL(state, oauth2.S256ChallengeOption(verifier))
}

// Trocar troca o code pelo ID token e o valida (assinatura, emissor, aud e validade).
func (g *Google) Trocar(ctx context.Context, code, verifier string) (usuarios.ContaGoogle, error) {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()

	tok, err := g.oauth.Exchange(ctx, code, oauth2.VerifierOption(verifier))
	if err != nil {
		var recusa *oauth2.RetrieveError
		if errors.As(err, &recusa) && recusa.ErrorCode == "invalid_grant" {
			return usuarios.ContaGoogle{}, ErrLoginExpirado
		}
		return usuarios.ContaGoogle{}, fmt.Errorf("trocar code no Google: %w", err)
	}

	bruto, ok := tok.Extra("id_token").(string)
	if !ok {
		return usuarios.ContaGoogle{}, errors.New("google não devolveu id_token")
	}
	idToken, err := g.verificador.Verify(ctx, bruto)
	if err != nil {
		return usuarios.ContaGoogle{}, fmt.Errorf("validar id_token: %w", err)
	}

	var claims struct {
		Email         string `json:"email"`
		EmailVerified bool   `json:"email_verified"`
		Name          string `json:"name"`
	}
	if err := idToken.Claims(&claims); err != nil {
		return usuarios.ContaGoogle{}, fmt.Errorf("ler claims do id_token: %w", err)
	}
	if !claims.EmailVerified || claims.Email == "" {
		return usuarios.ContaGoogle{}, ErrEmailNaoVerificado
	}
	return usuarios.ContaGoogle{Sub: idToken.Subject, Email: claims.Email, Nome: claims.Name}, nil
}
