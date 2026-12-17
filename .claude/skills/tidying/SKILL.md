---
name: tidying
description: Identifica oportunidades de tidying (limpeza estrutural sem mudança de comportamento) durante uma tarefa e sugere separá-las da mudança de comportamento antes de commitar. Use quando uma tarefa revelar nomes ruins, duplicação, ifs confusos ou código morto fora do escopo da feature ou do fix.
---

# Tidying

*Tidying* ("tidy first", Kent Beck) é uma limpeza estrutural que não muda o comportamento
observável: renomear algo mal nomeado, extrair uma função, reordenar código, apagar código morto,
simplificar um `if`. Diferente de uma mudança de comportamento (feature ou fix), que altera o que o
sistema faz.

## Como identificar

Se a mudança pode ser descrita sem um verbo de negócio ("adiciona", "corrige", "permite"), é
tidying. Sinais comuns no meio de uma tarefa:

- Variável ou parâmetro com nome vago (`data`, `tmp`, `res`) no trecho que você está mexendo
- Lógica duplicada ou `if` confuso que dá para simplificar sem mudar o resultado
- Código morto (função exportada sem uso, ramo inalcançável)

## Regra prática

Ao notar tidying no meio de uma feature ou fix, **não misture no mesmo commit**. Avise o usuário e
pergunte se quer separar a limpeza antes de seguir.

## Uso pela skill code-review

Na revisão, registre como **Ponto de atenção** (não bloqueante), com arquivo, local e o que seria
limpo, e sugira um commit `refactor` separado. A revisão é somente leitura: **nunca** aplique.

## Esta skill avisa, não age

Não altere código para fazer tidying sem avisar e sem confirmação explícita. Quando confirmado,
vai em commit separado.

## Convenção de commit

```
refactor(escopo): :recycle: mensagem (#nº da issue)
```

Reutilize o escopo da mudança relacionada quando fizer sentido. Não existe tipo "tidying": o
`refactor` cobre esse caso.
