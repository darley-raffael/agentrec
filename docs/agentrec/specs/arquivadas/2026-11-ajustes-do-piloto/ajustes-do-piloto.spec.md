# Ajustes do piloto: itens pelo separador, recview sem escape à toa e "mais próximo por grupo"

> Status: **aprovada** em 2026-11-28 (sugestões do uso no piloto; decisões delegadas ao agente).

## Contexto e objetivo

O uso do agentrec no projeto piloto trouxe três atritos:

- numa lista gravada numa linha (`%agentrec_list: Testes ,`), `-s Testes=a,b` é recusado e é
  preciso repetir o `-s` para cada item;
- o `recview` escapa `;` (`\;`) até em campos de texto que não são lista, onde o `;` não tem
  significado especial;
- falta um filtro "o registro mais próximo de um valor, por grupo", que o protótipo `.kv` tinha
  (`--perto idade=24`: para cada vídeo, a leitura com idade mais próxima de 24 h).

## Regras de negócio

### Itens pelo separador

- RN-1: Numa lista numa linha, um valor enviado numa escrita (`insert`, `update` set/append,
  `upsert`, pela CLI ou pelo MCP) que contém o separador declarado é dividido em itens, como se
  cada item tivesse sido enviado separado. `-s Testes=C1,C2` equivale a
  `-s Testes=C1 -s Testes=C2`. Isso substitui a recusa anterior do item com separador.
- RN-2: Em lista no estilo de campo repetido (sem separador declarado), o valor continua sendo um
  item só.

### Recview

- RN-3: No `recview`, o `;` só é escapado (`\;`) em colunas de lista (campo declarado com
  `%agentrec_list` ou repetido em algum registro). Nas outras colunas, o `;` sai como está. Os
  demais escapes (`\\`, `\|`, `\n`) não mudam.
- RN-4: O separador de itens do `recview` continua sendo `;` para qualquer lista, qualquer que
  seja o estilo no arquivo.

### Mais próximo por grupo

- RN-5: `query` aceita `nearest: Campo=valor` (CLI: `--nearest Campo=valor`): dos registros que
  satisfazem as condições, fica só o de `Campo` mais próximo do valor, comparando pelo tipo
  (número ou data; outro tipo é recusado).
- RN-6: Com `per` (um ou mais campos; CLI `--per A,B`), a escolha é feita para cada combinação de
  valores desses campos: um registro por grupo. Sem `per`, o resultado é um registro só.
- RN-7: Registros sem `Campo`, ou com valor ilegível no tipo, ficam de fora. Em empate de
  distância, fica o registro que aparece primeiro no arquivo. Ordenação, projeção, `limit` e
  `expand` se aplicam depois da escolha, e o total do cabeçalho conta os registros escolhidos.
  Sem ordenação, o resultado fica na ordem do arquivo.

## Casos de borda e erros

- `nearest` sem `=` ou com valor ilegível no tipo do campo: recusado com exemplo.
- `per` com campo de lista: o registro concorre em cada grupo de item, como no `group_by` do
  `aggregate`.
- `per` sem `nearest`: recusado.
- Registro sem o campo de `per`: entra no grupo de valor vazio (como no `aggregate`).
- Campo alvo sem `%type` com algum valor não numérico: é inferido como texto e o `nearest` é
  recusado; com `%type` declarado, o valor ilegível só fica de fora.
- Item vazio resultante da divisão (`a,,b`): descartado, como já acontece.

## Critérios de aceite

- CA-1 (RN-1): Com `%agentrec_list: Testes ,`, `upsert -s Id=a1 -s Testes=C1,C2` grava
  `Testes: C1, C2`; `--append Testes=C3,C4` grava `Testes: C1, C2, C3, C4`; pelo MCP,
  `"Testes": "C1,C2"` e `["C1,C2"]` dão o mesmo resultado.
- CA-2 (RN-2): Num campo repetido sem `%agentrec_list`, `-s Tags=a,b` grava uma linha `Tags: a,b`.
- CA-3 (RN-3): Uma coluna de texto com `ruim; mas ok` sai sem escape; uma coluna de lista com
  item `a;b` sai `a\;b`.
- CA-4 (RN-5, RN-6): Leituras de dois vídeos em várias idades; `--nearest Idade=24 --per Video`
  traz uma leitura por vídeo, a de idade mais próxima de 24.
- CA-5 (RN-7): Empate (idades 20 e 28 com alvo 24) fica com a primeira do arquivo; registro sem
  `Idade` não entra.
- CA-6 (RN-5): `--nearest Texto=x` num campo de texto é recusado; `--per` sem `--nearest` também.

## Fora do escopo

- Apagar o arquivo de trava (ver o changelog: ele é oculto e fica de propósito).
- Campo derivado da chave (`ent` do `.kv`): o grupo usa um campo de verdade (`Video`).

## Perguntas em aberto

Nenhuma.

## Rastreabilidade

| Regra | Critério | Teste |
|---|---|---|
| RN-1 | CA-1 | `internal/ops/lists_test.go` › `TestSplitItems`, `TestOneLineListWrite`; `internal/cli/cli_test.go` › `TestEndToEnd` (upsert e `--append C3,,C4,`); `internal/mcp/server_test.go` › `TestNearestMCP` (string e array) |
| RN-2 | CA-2 | `TestSplitItems` (estilo repetido mantém `a,b`) |
| RN-3, RN-4 | CA-3 | `internal/render/render_test.go` › `TestRecviewSemicolonOnlyEscapedInLists`; `TestNearestMCP` (via `query`, com `IsList` do schema) |
| RN-5, RN-6 | CA-4 | `internal/ops/nearest_test.go` › `TestNearest`, `TestNearestReviewFixes` (lista no `per`, grupo vazio, ordem do arquivo); `TestNearestMCP`; `TestEndToEnd` |
| RN-7 | CA-5 | `TestNearest` (empate, sem o campo, where/sort/limit); `TestNearestReviewFixes` (valor ilegível com `%type`, datas distantes) |
| RN-5 | CA-6 | `TestNearest` (texto, `per` sem `nearest`, valor inválido); `TestEndToEnd` (`--per` sem `--nearest`) |
