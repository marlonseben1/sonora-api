package usuarios

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// errIdentidadeJaExiste indica que outra request criou a mesma identidade antes desta.
var errIdentidadeJaExiste = errors.New("identidade já existe")

// Repository lê e grava usuarios e identidades.
type Repository struct {
	db *gorm.DB
}

// NewRepository recebe o pool aberto no boot.
func NewRepository(db *gorm.DB) *Repository {
	return &Repository{db: db}
}

// BuscarPorIdentidade acha a conta pelo provedor e sub. ok é false se não existir.
func (r *Repository) BuscarPorIdentidade(ctx context.Context, provedor, sub string) (u Usuario, idt Identidade, ok bool, err error) {
	err = r.db.WithContext(ctx).Where("provedor = ? AND sub = ?", provedor, sub).Take(&idt).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return Usuario{}, Identidade{}, false, nil
	}
	if err != nil {
		return Usuario{}, Identidade{}, false, fmt.Errorf("buscar identidade: %w", err)
	}
	if err := r.db.WithContext(ctx).Where("id = ?", idt.UsuarioID).Take(&u).Error; err != nil {
		return Usuario{}, Identidade{}, false, fmt.Errorf("buscar usuário: %w", err)
	}
	return u, idt, true, nil
}

// RegistrarLogin guarda o e-mail atual do provedor na identidade e na conta e cancela a
// exclusão agendada, se houver.
func (r *Repository) RegistrarLogin(ctx context.Context, usuarioID, identidadeID uuid.UUID, email string, agora time.Time) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Model(&Identidade{}).Where("id = ?", identidadeID).Update("email", email).Error; err != nil {
			return fmt.Errorf("atualizar e-mail da identidade: %w", err)
		}
		// Só toca na linha (e no atualizado_em) quando algo muda de fato.
		err := tx.Model(&Usuario{}).
			Where("id = ? AND (email <> ? OR exclusao_agendada_em IS NOT NULL)", usuarioID, email).
			Updates(map[string]any{"email": email, "exclusao_agendada_em": nil, "atualizado_em": agora}).Error
		if err != nil {
			return fmt.Errorf("atualizar conta no login: %w", err)
		}
		return nil
	})
}

// BuscarPorID acha a conta ativa. ok é false se ela não existir (já apagada) ou tiver a
// exclusão agendada: o access token que sobrou do pedido de exclusão deixa de valer, e só
// entrar de novo com o Google (que cancela a exclusão) devolve o acesso.
func (r *Repository) BuscarPorID(ctx context.Context, id uuid.UUID) (u Usuario, ok bool, err error) {
	err = r.db.WithContext(ctx).Where("id = ? AND exclusao_agendada_em IS NULL", id).Take(&u).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return Usuario{}, false, nil
	}
	if err != nil {
		return Usuario{}, false, fmt.Errorf("buscar usuário: %w", err)
	}
	return u, true, nil
}

// BuscarPorNomeUsuario acha a conta pelo nome de usuário exato. ok é false se não existir.
func (r *Repository) BuscarPorNomeUsuario(ctx context.Context, nome string) (u Usuario, ok bool, err error) {
	err = r.db.WithContext(ctx).Where("nome_usuario = ?", nome).Take(&u).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return Usuario{}, false, nil
	}
	if err != nil {
		return Usuario{}, false, fmt.Errorf("buscar usuário pelo nome: %w", err)
	}
	return u, true, nil
}

// Aceites lista tudo o que a pessoa já aceitou, em qualquer versão.
func (r *Repository) Aceites(ctx context.Context, usuarioID uuid.UUID) ([]AceiteTermo, error) {
	var aceites []AceiteTermo
	if err := r.db.WithContext(ctx).Where("usuario_id = ?", usuarioID).Find(&aceites).Error; err != nil {
		return nil, fmt.Errorf("listar aceites: %w", err)
	}
	return aceites, nil
}

// NomeUsuarioEmUso diz se alguma conta já escolheu esse nome.
func (r *Repository) NomeUsuarioEmUso(ctx context.Context, nome string) (bool, error) {
	var n int64
	if err := r.db.WithContext(ctx).Model(&Usuario{}).Where("nome_usuario = ?", nome).Count(&n).Error; err != nil {
		return false, fmt.Errorf("conferir nome de usuário: %w", err)
	}
	return n > 0, nil
}

// ConcluirPrimeiroAcesso grava o nome de usuário, o nome de exibição e os aceites juntos.
// Devolve errPrimeiroAcessoJaConcluido se a conta já tinha nome de usuário e
// errNomeUsuarioEmUso se outra conta pegou o nome antes.
func (r *Repository) ConcluirPrimeiroAcesso(ctx context.Context, usuarioID uuid.UUID, nomeUsuario, nomeExibicao string, aceites []AceiteTermo, agora time.Time) error {
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// O "nome_usuario IS NULL" garante que só a primeira de duas requests concorrentes grava.
		res := tx.Model(&Usuario{}).Where("id = ? AND nome_usuario IS NULL", usuarioID).Updates(map[string]any{
			"nome_usuario":             nomeUsuario,
			"nome_usuario_definido_em": agora,
			"nome_exibicao":            nomeExibicao,
			"atualizado_em":            agora,
		})
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected == 0 {
			// Nenhuma linha mudou: ou o primeiro acesso já foi feito, ou a conta não existe mais.
			var n int64
			if err := tx.Model(&Usuario{}).Where("id = ?", usuarioID).Count(&n).Error; err != nil {
				return err
			}
			if n == 0 {
				return errUsuarioNaoEncontrado
			}
			return errPrimeiroAcessoJaConcluido
		}
		return criarAceites(tx, aceites)
	})
	switch {
	case errors.Is(err, errPrimeiroAcessoJaConcluido), errors.Is(err, errUsuarioNaoEncontrado):
		return err
	case errors.Is(err, gorm.ErrDuplicatedKey):
		return errNomeUsuarioEmUso
	case err != nil:
		return fmt.Errorf("concluir primeiro acesso: %w", err)
	}
	return nil
}

// AlterarConta grava só as colunas da mudança. Trocar o nome de usuário também marca agora
// como a data da escolha, e só acontece se a última foi há pelo menos 30 dias: a condição vai
// no próprio UPDATE para duas trocas ao mesmo tempo não furarem o prazo. Devolve
// errTrocaNomeUsuarioCedo nesse caso, errNomeUsuarioEmUso se outra conta já tem o nome e
// errUsuarioNaoEncontrado se a conta não existe mais.
func (r *Repository) AlterarConta(ctx context.Context, usuarioID uuid.UUID, m mudancaConta, agora time.Time) error {
	colunas := map[string]any{"atualizado_em": agora}
	if m.nomeExibicao != nil {
		colunas["nome_exibicao"] = *m.nomeExibicao
	}
	if m.bio != nil {
		colunas["bio"] = *m.bio
	}
	q := r.db.WithContext(ctx).Model(&Usuario{}).Where("id = ?", usuarioID)
	if m.nomeUsuario != nil {
		colunas["nome_usuario"] = *m.nomeUsuario
		colunas["nome_usuario_definido_em"] = agora
		q = q.Where("(nome_usuario_definido_em IS NULL OR nome_usuario_definido_em <= ?)", agora.Add(-intervaloTrocaNomeUsuario))
	}
	res := q.Updates(colunas)
	switch {
	case errors.Is(res.Error, gorm.ErrDuplicatedKey):
		return errNomeUsuarioEmUso
	case res.Error != nil:
		return fmt.Errorf("alterar conta: %w", res.Error)
	case res.RowsAffected == 1:
		return nil
	}
	var n int64
	if err := r.db.WithContext(ctx).Model(&Usuario{}).Where("id = ?", usuarioID).Count(&n).Error; err != nil {
		return fmt.Errorf("conferir conta: %w", err)
	}
	if n == 0 {
		return errUsuarioNaoEncontrado
	}
	return errTrocaNomeUsuarioCedo
}

// Favoritos lista os álbuns do top 4 da pessoa, em ordem.
func (r *Repository) Favoritos(ctx context.Context, usuarioID uuid.UUID) ([]AlbumDoTop, error) {
	var albuns []AlbumDoTop
	err := r.db.WithContext(ctx).Raw(`
		SELECT a.mbid, a.titulo, a.credito, a.ano, a.tem_capa, a.capa_versao
		FROM favoritos f
		JOIN albuns a ON a.id = f.album_id
		WHERE f.usuario_id = ?
		ORDER BY f.posicao`, usuarioID).Scan(&albuns).Error
	if err != nil {
		return nil, fmt.Errorf("listar favoritos: %w", err)
	}
	return albuns, nil
}

// SubstituirFavoritos apaga o top 4 da pessoa e grava a lista nova, na ordem dela, numa
// transação. Devolve errUsuarioNaoEncontrado se a conta não existe mais.
func (r *Repository) SubstituirFavoritos(ctx context.Context, usuarioID uuid.UUID, albumIDs []uuid.UUID) error {
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// Trava a conta para dois saves ao mesmo tempo rodarem um depois do outro. Sem isso,
		// o segundo não enxerga as linhas que o primeiro inseriu, não as apaga e esbarra na
		// chave primária ao inserir as dele. NO KEY: não segura quem só grava uma linha que
		// aponta para a conta (uma escuta, uma sessão).
		var n int64
		if err := tx.Raw(`SELECT count(*) FROM (SELECT 1 FROM usuarios WHERE id = ? FOR NO KEY UPDATE) t`, usuarioID).Scan(&n).Error; err != nil {
			return err
		}
		if n == 0 {
			return errUsuarioNaoEncontrado
		}
		if err := tx.Where("usuario_id = ?", usuarioID).Delete(&favorito{}).Error; err != nil {
			return err
		}
		if len(albumIDs) == 0 {
			return nil
		}
		linhas := make([]favorito, 0, len(albumIDs))
		for i, id := range albumIDs {
			linhas = append(linhas, favorito{UsuarioID: usuarioID, Posicao: i + 1, AlbumID: id})
		}
		return tx.Create(&linhas).Error
	})
	if errors.Is(err, errUsuarioNaoEncontrado) {
		return err
	}
	if err != nil {
		return fmt.Errorf("substituir favoritos: %w", err)
	}
	return nil
}

// Identidades lista os logins externos da conta.
func (r *Repository) Identidades(ctx context.Context, usuarioID uuid.UUID) ([]Identidade, error) {
	var lista []Identidade
	if err := r.db.WithContext(ctx).Where("usuario_id = ?", usuarioID).Order("criado_em").Find(&lista).Error; err != nil {
		return nil, fmt.Errorf("listar identidades: %w", err)
	}
	return lista, nil
}

// Sessoes lista as sessões da conta, da mais nova para a mais antiga, sem nada dos refresh.
// A tabela é do login, mas só a exportação precisa dela aqui, e só para ler.
func (r *Repository) Sessoes(ctx context.Context, usuarioID uuid.UUID) ([]SessaoExportada, error) {
	var lista []SessaoExportada
	err := r.db.WithContext(ctx).Raw(`
		SELECT user_agent, criado_em, ultimo_uso_em, expira_em, revogada_em, motivo_revogacao
		FROM sessoes WHERE usuario_id = ?
		ORDER BY criado_em DESC`, usuarioID).Scan(&lista).Error
	if err != nil {
		return nil, fmt.Errorf("listar sessões: %w", err)
	}
	return lista, nil
}

// AgendarExclusao marca a conta para ser apagada em apagarEm e revoga todas as sessões dela,
// juntas. As sessões são do login, mas revogar aqui, na mesma transação, evita conta marcada
// com as sessões de antes vivas. Fica de fora um caso raro: um login em outro aparelho que
// cancela a exclusão um instante antes deste pedido e só cria a sessão depois dele; essa
// sessão nasce viva numa conta marcada, e o access token dela dá 401 até a pessoa entrar de
// novo. Devolve errUsuarioNaoEncontrado se a conta não existe mais ou já tinha a exclusão
// agendada.
func (r *Repository) AgendarExclusao(ctx context.Context, usuarioID uuid.UUID, apagarEm, agora time.Time) error {
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		res := tx.Model(&Usuario{}).Where("id = ? AND exclusao_agendada_em IS NULL", usuarioID).
			Updates(map[string]any{"exclusao_agendada_em": apagarEm, "atualizado_em": agora})
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected == 0 {
			return errUsuarioNaoEncontrado
		}
		return tx.Exec(`UPDATE sessoes SET revogada_em = ?, motivo_revogacao = 'exclusao'
			WHERE usuario_id = ? AND revogada_em IS NULL`, agora, usuarioID).Error
	})
	if errors.Is(err, errUsuarioNaoEncontrado) {
		return err
	}
	if err != nil {
		return fmt.Errorf("agendar exclusão: %w", err)
	}
	return nil
}

// ApagarContasVencidas apaga as contas com a exclusão vencida. O ON DELETE CASCADE leva
// identidades, sessões, tokens, aceites, escutas e favoritos; álbuns e artistas ficam.
func (r *Repository) ApagarContasVencidas(ctx context.Context, agora time.Time) (int64, error) {
	res := r.db.WithContext(ctx).Where("exclusao_agendada_em <= ?", agora).Delete(&Usuario{})
	if res.Error != nil {
		return 0, fmt.Errorf("apagar contas vencidas: %w", res.Error)
	}
	return res.RowsAffected, nil
}

// RegistrarAceites grava os aceites. Aceitar de novo uma versão já aceita não muda nada.
// Devolve errUsuarioNaoEncontrado se a conta não existe mais.
func (r *Repository) RegistrarAceites(ctx context.Context, aceites []AceiteTermo) error {
	err := criarAceites(r.db.WithContext(ctx), aceites)
	if errors.Is(err, gorm.ErrForeignKeyViolated) {
		return errUsuarioNaoEncontrado
	}
	if err != nil {
		return fmt.Errorf("registrar aceites: %w", err)
	}
	return nil
}

func criarAceites(db *gorm.DB, aceites []AceiteTermo) error {
	if len(aceites) == 0 {
		return nil
	}
	return db.Clauses(clause.OnConflict{DoNothing: true}).Create(&aceites).Error
}

// Criar grava a conta e a identidade juntas. Devolve errIdentidadeJaExiste se a identidade já
// tiver sido criada por outra request.
func (r *Repository) Criar(ctx context.Context, u Usuario, idt Identidade) error {
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(&u).Error; err != nil {
			return err
		}
		return tx.Create(&idt).Error
	})
	if errors.Is(err, gorm.ErrDuplicatedKey) {
		return errIdentidadeJaExiste
	}
	if err != nil {
		return fmt.Errorf("criar conta: %w", err)
	}
	return nil
}
