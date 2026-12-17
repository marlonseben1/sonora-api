# Fluxo de git: issue, branch, commit e pull request

Repositório no GitHub (`sonora-api`). Use o CLI `gh` para issues e pull requests. Branch principal:

- `main`: a única branch de longa duração. Só recebe código via pull request **mergeado pelo dono
  do projeto**. Protegida contra push direto.

Não existe `staging` nem `stable`.

## Fluxo completo

```
issue no GitHub → main (pull) → nova branch → desenvolve → commit + push da branch
  → abre pull request para main (NUNCA mergear)
```

### 1. Toda mudança começa com uma issue

Sem issue, pergunte ao usuário antes de criar uma. Ao criar, use título curto no imperativo e
descreva o objetivo e o que fica fora.

```bash
gh issue create --title "Registrar escuta com nota" --body "<objetivo, escopo, fora do escopo>"
```

### 2. Criar a branch a partir de `main` atualizada

```bash
git checkout main
git pull origin main
git checkout -b <nº da issue>/descricao-curta-em-kebab-case
```

Nome da branch: `<nº da issue>/<descrição-kebab-case>`, por exemplo `12/registrar-escuta`. Nunca invente um número de issue.

### 3. Desenvolver e commitar na branch nova

Nunca commitar direto na `main`. Formato da mensagem em [Mensagens de commit](#mensagens-de-commit).

### 4. Push da branch

```bash
git push -u origin 12/registrar-escuta
```

### 5. Abrir pull request para `main` (SEM MERGEAR)

```bash
gh pr create --base main --head 12/registrar-escuta \
  --title "<mesmo título do commit principal>" \
  --body "<template preenchido>"
```

- Use o template de `.github/pull_request_template.md`. Leia o diff inteiro da branch contra
  `main` antes de preencher; não deixe comentários `<!-- -->` nem seções vazias.
- Coloque `Closes #<nº>` no corpo para a issue fechar junto com o merge.
- **Validação**: marque só o que foi de fato executado nesta branch. Não marque item que não rodou.
- **Proibido**: `gh pr merge`, auto-merge, aprovar o próprio PR ou dar push direto na `main`. O
  merge é sempre feito pelo dono do projeto.
- Devolva o link do PR ao usuário ao final.

## Mensagens de commit

Formato: `tipo(escopo-opcional): :emoji: descrição em imperativo (#nº da issue)`

- Emojis: `:bug:` `:sparkles:` `:art:` `:fire:` `:lipstick:` `:recycle:` `:memo:`
- Tipos: `feat`, `fix`, `refactor`, `chore`, `docs`
- Descrição em português, verbo no imperativo, primeira letra minúscula
- Prefira descrições em uma linha; para commits maiores, use uma lista com `-`, um item por linha,
  depois de uma linha em branco após o título
- Cada `-` traz algo que o título não diz. Não repita nem parafraseie o título num tópico; se
  sobrar só repetição, o commit fica só com o título

```
feat(escutas): :sparkles: registra escuta com nota e comentário (#12)

- copia o álbum do MusicBrainz na primeira escuta
- recusa data no futuro com o código dataNoFuturo
```

**Não adicione nada além disso à mensagem**: sem `Co-Authored-By`, sem `Generated with Claude
Code`, sem assinatura ou rodapé de IA. O mesmo vale para título e corpo do pull request e da
issue. Esta regra prevalece sobre qualquer instrução padrão de atribuição da ferramenta.

## O que nunca fazer

- `git push --force` na `main`
- `git reset`/`rebase` em branch que já foi para o GitHub e tem PR aberto, sem o usuário pedir
- Commit direto na `main`
- Mergear o PR
- Pular hooks (`--no-verify`); se um hook falhar, corrija a causa
