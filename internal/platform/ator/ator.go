// Package ator diz quem está chamando a API. Fica em platform para que qualquer domínio
// receba o Ator sem precisar importar o auth.
package ator

import "github.com/google/uuid"

// Ator é a pessoa logada que fez a request, tirada do access token.
type Ator struct {
	UsuarioID uuid.UUID
	SessaoID  uuid.UUID
}
