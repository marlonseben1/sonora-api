package usuarios

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
)

type repoFalso struct {
	usuarios    map[uuid.UUID]*Usuario
	identidades []*Identidade
	// criarFalhaUmaVez simula outra request criando a mesma conta antes desta.
	criarFalhaUmaVez *Usuario
}

func novoRepoFalso() *repoFalso {
	return &repoFalso{usuarios: map[uuid.UUID]*Usuario{}}
}

func (r *repoFalso) BuscarPorIdentidade(_ context.Context, provedor, sub string) (Usuario, Identidade, bool, error) {
	for _, idt := range r.identidades {
		if idt.Provedor == provedor && idt.Sub == sub {
			return *r.usuarios[idt.UsuarioID], *idt, true, nil
		}
	}
	return Usuario{}, Identidade{}, false, nil
}

func (r *repoFalso) RegistrarLogin(_ context.Context, usuarioID, identidadeID uuid.UUID, email string, _ time.Time) error {
	r.usuarios[usuarioID].ExclusaoAgendadaEm = nil
	for _, idt := range r.identidades {
		if idt.ID == identidadeID {
			idt.Email = email
		}
	}
	return nil
}

func (r *repoFalso) Criar(_ context.Context, u Usuario, idt Identidade) error {
	if outro := r.criarFalhaUmaVez; outro != nil {
		// A conta da outra request entra primeiro; a desta bate no UNIQUE (provedor, sub).
		r.criarFalhaUmaVez = nil
		r.usuarios[outro.ID] = outro
		r.identidades = append(r.identidades, &Identidade{ID: uuid.Must(uuid.NewV7()), UsuarioID: outro.ID, Provedor: idt.Provedor, Sub: idt.Sub})
		return errIdentidadeJaExiste
	}
	r.usuarios[u.ID] = &u
	r.identidades = append(r.identidades, &idt)
	return nil
}

func TestEntrarComGoogleCriaContaComNomeDoGoogle(t *testing.T) {
	repo := novoRepoFalso()
	svc := NewService(repo)

	u, err := svc.EntrarComGoogle(context.Background(), ContaGoogle{Sub: "1", Email: "ana@x.com", Nome: "Ana Souza"})
	if err != nil {
		t.Fatalf("EntrarComGoogle: %v", err)
	}

	if u.NomeExibicao != "Ana Souza" {
		t.Errorf("nome de exibição %q, esperava %q", u.NomeExibicao, "Ana Souza")
	}
	if !u.PrimeiroAcessoPendente() {
		t.Error("conta nova deveria ter primeiro acesso pendente")
	}
	if len(repo.usuarios) != 1 || len(repo.identidades) != 1 {
		t.Errorf("esperava 1 usuário e 1 identidade, vieram %d e %d", len(repo.usuarios), len(repo.identidades))
	}
}

func TestNomeExibicaoInicial(t *testing.T) {
	casos := []struct {
		nome, email, want string
	}{
		{"Ana Souza", "ana@x.com", "Ana Souza"},
		{"   ", "ana.souza@x.com", "ana.souza"},
		{"", "ana@x.com", "ana"},
		// Corta em 30 caracteres, não em 30 bytes: "ç" e "ã" ocupam 2 bytes cada.
		{"Conceição Aparecida da Conceição Silva", "c@x.com", "Conceição Aparecida da Conceiç"},
	}
	for _, c := range casos {
		if got := nomeExibicaoInicial(c.nome, c.email); got != c.want {
			t.Errorf("nomeExibicaoInicial(%q, %q) = %q, esperava %q", c.nome, c.email, got, c.want)
		}
	}
}

func TestEntrarComGoogleNumaContaExistenteCancelaAExclusao(t *testing.T) {
	repo := novoRepoFalso()
	svc := NewService(repo)
	primeira, err := svc.EntrarComGoogle(context.Background(), ContaGoogle{Sub: "1", Email: "ana@x.com", Nome: "Ana"})
	if err != nil {
		t.Fatalf("primeiro login: %v", err)
	}
	agendada := time.Now()
	repo.usuarios[primeira.ID].ExclusaoAgendadaEm = &agendada

	u, err := svc.EntrarComGoogle(context.Background(), ContaGoogle{Sub: "1", Email: "ana@novo.com", Nome: "Ana"})
	if err != nil {
		t.Fatalf("segundo login: %v", err)
	}

	if u.ID != primeira.ID || len(repo.usuarios) != 1 {
		t.Error("criou outra conta para a mesma identidade")
	}
	if u.ExclusaoAgendadaEm != nil || repo.usuarios[u.ID].ExclusaoAgendadaEm != nil {
		t.Error("a exclusão agendada não foi cancelada")
	}
	if repo.identidades[0].Email != "ana@novo.com" {
		t.Errorf("e-mail da identidade %q, esperava o do último login", repo.identidades[0].Email)
	}
}

func TestEntrarComGoogleAoMesmoTempoUsaAContaCriadaPelaOutraRequest(t *testing.T) {
	repo := novoRepoFalso()
	outra := &Usuario{ID: uuid.Must(uuid.NewV7()), NomeExibicao: "Ana"}
	repo.criarFalhaUmaVez = outra
	svc := NewService(repo)

	u, err := svc.EntrarComGoogle(context.Background(), ContaGoogle{Sub: "1", Email: "ana@x.com", Nome: "Ana"})
	if err != nil {
		t.Fatalf("EntrarComGoogle: %v", err)
	}

	if u.ID != outra.ID || len(repo.usuarios) != 1 {
		t.Error("deveria seguir com a conta criada pela outra request")
	}
}
