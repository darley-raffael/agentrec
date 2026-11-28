# Listas declaradas e objetos no JSON

> Status: **aprovada** em 2026-11-28 (o usuário delegou as decisões; ver o plano).

## Contexto e objetivo

No recfile, uma lista é um campo repetido. Nada no esquema diz que um campo é lista, então um
campo com um item só sai como texto no JSON e como lista quando tem dois, a lista vazia não
existe e listas longas ocupam muitas linhas. Objetos também não existem: o agentrec achata
`Opcoes.timeout` em `Opcoes_timeout` na escrita, mas devolve os campos achatados na leitura.

Objetivo: declarar listas no esquema, com a opção de gravá-las numa linha só, e reconstruir
objetos na saída JSON, mantendo todo arquivo válido para o GNU recutils.

## Regras de negócio

### Listas declaradas

- RN-1: O descritor `%agentrec_list: Campo` declara que o campo é lista. No `json`, o campo sai
  sempre como array, mesmo com um item, e `describe` o mostra como lista.
- RN-2: Com separador, `%agentrec_list: Campo ,` (o separador é o texto depois do nome do campo,
  sem os espaços em volta), a lista é gravada numa linha só (`Tags: infra, dados`). Na leitura, o
  valor é dividido pelo separador e cada item tem os espaços aparados; todas as operações
  (filtros, tipos, enum, `append`, agregações, `expand`, saída) tratam os itens como no estilo de
  campo repetido.
- RN-3: No estilo numa linha, uma linha com valor vazio (`Tags:`) é uma lista vazia, diferente de
  campo ausente: `json` mostra `[]`, `present` casa e `missing` não casa. Gravar uma lista vazia
  (`[]`) nesse estilo grava `Tags:` vazio; no estilo de campo repetido, lista vazia continua sendo
  campo ausente.
- RN-4: Um item que contém o separador é recusado na escrita, com a explicação.
- RN-5: Um registro editado à mão no outro estilo continua sendo lido: no estilo numa linha,
  campos repetidos têm seus itens somados. A próxima escrita que alterar o campo grava no estilo
  declarado. Registros não alterados não são reformatados.

### Objetos no JSON

- RN-6: O descritor `%agentrec_nested: Prefixo` faz a saída `json` agrupar os campos `Prefixo_x`
  num objeto `"Prefixo": {"x": ...}`. Vários prefixos podem ser declarados; um prefixo declarado
  dentro de outro (`Opcoes` e `Opcoes_rede`) gera objeto dentro de objeto.
- RN-7: Filtros, `fields`, `sort`, `group_by` e as escritas continuam usando os nomes achatados
  (`Opcoes_timeout`); a escrita continua aceitando objetos aninhados, achatados como hoje.
- RN-8: `describe` mostra os prefixos declarados como objetos.

### Compatibilidade

- RN-9: Os descritores novos são ignorados pelo GNU recutils, e arquivos com listas numa linha
  continuam válidos para ele (o campo é um texto comum).
- RN-10: Como o GNU confere `%type` contra a linha inteira, o tipo dos itens de uma lista numa
  linha é declarado com `%agentrec_type: Campo tipo` (mesma sintaxe de `%type`, lida só pelo
  agentrec). Um `%type` diferente de `line` num campo declarado como lista numa linha é erro de
  esquema, com a indicação de usar `%agentrec_type`.

## Casos de borda e erros

- `%agentrec_list` com separador de mais de um caractere (`; `): aceito; o separador é aparado
  na declaração e gravado seguido de um espaço.
- Item vazio entre separadores (`a,,b`): ignorado na leitura; itens vazios enviados numa escrita
  são descartados (um `append` só de itens vazios é recusado).
- Separador de mais de um caractere: um item que começa ou termina com parte do separador é
  recusado, porque não seria lido de volta igual.
- Item com quebra de linha numa lista numa linha (edição à mão com `+`): uma escrita no campo é
  recusada, sem perder os valores.
- Separador declarado duas vezes com valores diferentes: vale o último, com aviso.
- Campo declarado com `%agentrec_list` e também `%unique`: no estilo numa linha, a linha é única
  e não há conflito; no estilo repetido, `%unique` continua valendo e o `describe` avisa a
  contradição.
- `%agentrec_nested` com prefixo sem nenhum campo `Prefixo_x` no registro: sem efeito, inclusive
  sobre um campo simples com o nome do prefixo.
- `%singular` numa lista numa linha compara a linha inteira, como o GNU.
- Campo simples com o mesmo nome do prefixo (`Opcoes` e `Opcoes_timeout` no mesmo registro): o
  valor do campo simples entra no objeto com a chave `"_"`.
- `fields` com um campo aninhado: o objeto sai só com os campos projetados.

## Critérios de aceite

- CA-1 (RN-1): Com `%agentrec_list: Tags`, um registro com uma tag só sai como `["x"]` no `json`,
  e `describe` mostra `Tags (list of ...)`.
- CA-2 (RN-2): Com `%agentrec_list: Tags ,`, inserir `Tags=[a, b]` grava `Tags: a, b`; o filtro
  `Tags has b` casa; `append` de `c` grava `Tags: a, b, c`; `aggregate --group-by Tags` põe o
  registro em `a`, `b` e `c`.
- CA-3 (RN-2, RN-10): Com `%agentrec_type: Tags enum a b c` e estilo numa linha, `Tags: a, x`
  dá erro de enum no item `x`; com `%type` no lugar de `%agentrec_type`, o erro é de esquema.
- CA-4 (RN-3): `Tags:` vazio sai `[]` e casa com `present`; inserir `Tags=[]` grava `Tags:`.
- CA-5 (RN-4): Inserir o item `a,b` com separador `,` é recusado.
- CA-6 (RN-5): Um registro com `Tags` repetido à mão no estilo numa linha é lido com todos os
  itens e regravado numa linha na próxima alteração do campo.
- CA-7 (RN-6): Com `%agentrec_nested: Opcoes`, os campos `Opcoes_timeout` e `Opcoes_retry` saem
  como `"Opcoes": {"timeout": ..., "retry": ...}`; com `Opcoes_rede` também declarado,
  `Opcoes_rede_porta` sai em `"Opcoes": {"rede": {"porta": ...}}`.
- CA-8 (RN-7): `-w 'Opcoes_timeout > 10'` e `--fields Opcoes_timeout` continuam funcionando.
- CA-9 (RN-9, RN-10): Um arquivo com `%agentrec_list` (nos dois estilos, com itens `enum` e
  `int` por `%agentrec_type`) e `%agentrec_nested`, escrito pelo agentrec, passa no `recfix`.

## Fora do escopo

- Escape do separador dentro de um item (o item é recusado).
- Reformatar registros não alterados para o estilo declarado.
- Objetos no `recview` e no `rec` (continuam achatados).

## Perguntas em aberto

Nenhuma.

## Rastreabilidade

| Regra | Critério | Teste |
|---|---|---|
| RN-1 | CA-1 | `internal/ops/lists_test.go` › `TestDeclaredList` |
| RN-2 | CA-2 | `TestOneLineListRead` (filtros `has`/`in`, recview, aggregate por item); `TestOneLineListWrite` (insert, append); `TestOneLineListReviewFixes` (separador de vários caracteres, `a::::b`, tab, sum/max por item) |
| RN-2, RN-10 | CA-3 | `TestOneLineListRead` (enum por item com `%agentrec_type`); `TestOneLineListReviewFixes` (`%type` enum é erro, `%type line` passa) |
| RN-3 | CA-4 | `TestOneLineListRead` (`present`/`missing`, `[]`); `TestOneLineListWrite` (`[]` grava `Tags:`, `null` remove); `internal/cli/cli_test.go` › `TestEndToEnd` (`-s Tags=`, `--json []`, `--unset`) |
| RN-4 | CA-5 | `TestOneLineListWrite` (item com `,`); `TestOneLineListReviewFixes` (conversão que gera o separador, borda de separador, quebra de linha) |
| RN-5 | CA-6 | `TestOneLineListRead` (linhas repetidas lidas juntas); `TestOneLineListWrite` (append regrava, outros registros intactos); `TestOneLineListReviewFixes` (upsert) |
| RN-6 | CA-7 | `internal/ops/nested_test.go` › `TestNested` (objeto dentro de objeto, chave `_`, prefixo sem campos) |
| RN-7 | CA-8 | `TestNested` (filtro, fields e sort achatados; escrita de objeto) |
| RN-8 | — | `TestNested` (`describe` mostra o objeto) |
| RN-9, RN-10 | CA-9 | `nested_test.go` › `TestListsNestedGNU` (roda onde o `recfix` está instalado, como no CI) |
