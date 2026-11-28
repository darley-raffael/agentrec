# Campos derivados por regex e formatos de saída para humanos

> Status: **aprovada** em 2026-11-28 (issues #8 e #9; decisões delegadas ao agente).

## Contexto e objetivo

- #8: chaves compostas como `ITEM@24h` obrigam a repetir `Item: ITEM` em todos os registros para
  filtrar e agrupar por item, uma duplicação que pode ficar inconsistente.
- #9: o `recview` é ótimo para agentes, mas difícil de ler no terminal; falta uma tabela alinhada
  e uma tabela Markdown para colar em notas.

## Regras de negócio

### Campos derivados

- RN-1: `%agentrec_derive: Campo Origem regex` declara um campo virtual, calculado na leitura a
  partir de `Origem`: o valor é o primeiro grupo de captura da regex (ou o trecho casado, se a
  regex não tem grupo). Sem casamento, o campo fica ausente naquele registro. A regex segue a
  sintaxe RE2.
- RN-2: O campo derivado pode ser usado em filtros (`-w`), projeção (`-f`), ordenação (`--sort`),
  `aggregate --group-by`, `--nearest`/`--per` e aparece no `describe`. Ele não aparece na saída
  quando não é projetado.
- RN-3: O campo derivado nunca é gravado: uma escrita que o envia é recusada, e um registro que o
  tem gravado é erro no `validate`. Remover o valor gravado (`update --unset`, ou `null`) é
  permitido, para corrigir arquivos migrados.
- RN-4: Se `Origem` é lista, cada item gera um valor. O tipo do campo derivado pode ser declarado
  com `%agentrec_type` (para comparar como número ou data); sem isso, é inferido dos valores.
- RN-5: Regex inválida ou `Origem` igual ao próprio campo é erro de esquema.

### Formatos para humanos

- RN-6: `query` e `aggregate` aceitam `--format table`: tabela com colunas alinhadas, uma linha de
  cabeçalho e uma de separação, valores de lista unidos por `, `, quebras de linha mostradas como
  `↵`. Antes da tabela vem uma linha com o tipo e a contagem (`Leitura: 2 of 5 records`).
- RN-7: Em `table`, cada célula é cortada em `--width` caracteres (padrão 40; `0` desliga), com
  `…` no fim.
- RN-8: `--format md` gera uma tabela Markdown (`| a | b |` e `|---|---|`), sem corte, com `|`
  escapado e quebras de linha como `<br>`, precedida da mesma linha de contagem.
- RN-9: Com `--expand`, as tabelas dos registros referenciados vêm depois, cada uma com sua linha
  de contagem.

## Casos de borda e erros

- Origem ausente no registro: campo derivado ausente.
- Campo derivado com o mesmo nome de um campo de `%type`, `%mandatory` ou `%allowed`: permitido
  (o esquema documenta), mas o valor nunca é gravado.
- `--width` negativo, 1 ou 2: recusado (o mínimo é 3, para sobrar texto antes do `…`); `0`
  desliga o corte. Nomes de coluna nunca são cortados.
- Resultado vazio sem projeção: só a linha de contagem.
- Origem que não é campo do tipo: aviso. Derivado em `%mandatory`: aviso, porque o GNU o daria
  como ausente. Tipo declarado do derivado: conferido nos valores calculados, como aviso.
- Ciclo entre derivados: todos os campos do ciclo são recusados.
- Tabela: TAB vira espaço; caracteres largos (CJK, emoji) e acentos combinantes podem desalinhar,
  porque a largura é contada em caracteres.
- Largura contada em caracteres (runas), não em bytes, para alinhar acentos.

## Critérios de aceite

- CA-1 (RN-1, RN-2): Com `%agentrec_derive: Item Id ^([^@]+)`, `query -w 'Item in C7,C8' -f Id,Item`
  traz as leituras desses itens com `Item` preenchido.
- CA-2 (RN-2): `aggregate --group-by Item -m count` e `query --nearest Idade=24 --per Item`
  funcionam com o campo derivado.
- CA-3 (RN-3): `insert -s Item=x` é recusado; um registro com `Item:` gravado à mão é erro no
  `validate`.
- CA-4 (RN-4): Com `%agentrec_type: Num int` e `%agentrec_derive: Num Id @(\d+)h`,
  `--sort -Num` ordena numericamente.
- CA-5 (RN-5): Regex inválida é erro de esquema no `validate`.
- CA-6 (RN-6, RN-7): `--format table` alinha as colunas, mostra listas com `, ` e corta um texto
  de 60 caracteres em 40 com `…`; `--width 0` não corta.
- CA-7 (RN-8): `--format md` gera `| Id | Texto |`, `|---|---|` e escapa `|`.
- CA-8 (RN-6, RN-9): `aggregate --format table` e `query --expand ... --format table` funcionam.

## Fora do escopo

- Campos derivados de mais de uma origem ou por expressão que não seja regex.
- Cores e paginação no terminal.

## Perguntas em aberto

Nenhuma.

## Rastreabilidade

| Regra | Critério | Teste |
|---|---|---|
| RN-1, RN-2 | CA-1 | `internal/ops/derive_test.go` › `TestDerivedField` (filtro, projeção, ausente sem casamento, colunas padrão, rec) |
| RN-2 | CA-2 | `TestDerivedField` (aggregate por derivado, `--nearest`/`--per`) |
| RN-3 | CA-3 | `TestDerivedField` (insert, update e upsert recusados; gravado à mão é erro; `--unset` permitido) |
| RN-4 | CA-4 | `TestDerivedField` (`--sort -Num` com `%agentrec_type`, origem lista, derivado de derivado, tipo conferido) |
| RN-5 | CA-5 | `TestDerivedField` (regex inválida, origem igual, ciclo determinístico, origem desconhecida) |
| RN-6, RN-7 | CA-6 | `internal/ops/formats_test.go` › `TestHumanFormats` (alinhamento, listas, corte, `--width 0`, largura mínima, cabeçalho sem corte, TAB, resultado vazio) |
| RN-8 | CA-7 | `TestHumanFormats` (md com `|` e `\`) |
| RN-6, RN-9 | CA-8 | `TestHumanFormats` (tabelas do `expand`, aggregate em table e md) |
