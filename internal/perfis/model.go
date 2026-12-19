// Package perfis mostra o perfil de uma pessoa para quem está logado: cabeçalho, top 4,
// estatísticas, escutas recentes e o diário dela, só leitura.
package perfis

import (
	"errors"

	"github.com/marlonseben1/sonora-api/internal/escutas"
	"github.com/marlonseben1/sonora-api/internal/usuarios"
)

// Perfil é o que qualquer pessoa logada vê de uma conta. Nunca leva e-mail, id da conta nem
// data de exclusão.
type Perfil struct {
	NomeExibicao string                   `json:"nomeExibicao"`
	NomeUsuario  string                   `json:"nomeUsuario"`
	Bio          string                   `json:"bio"`
	Favoritos    []usuarios.AlbumFavorito `json:"favoritos"`
	Estatisticas escutas.Estatisticas     `json:"estatisticas"`
	// As escutas mais recentes, na ordem do diário (até 8).
	EscutasRecentes []escutas.Escuta `json:"escutasRecentes"`
	// EhVoce diz se o perfil é de quem chamou (o site mostra "Editar perfil").
	EhVoce bool `json:"ehVoce"`
} //	@name	Perfil

// errPerfilNaoEncontrado vale para nome que ninguém usa e para conta com exclusão agendada.
var errPerfilNaoEncontrado = errors.New("perfil não encontrado")
