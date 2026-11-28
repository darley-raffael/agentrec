# Operadores `in`, `nin`, `>=`, `<=` e operação `upsert`

> Status: **aprovada** em 2026-11-28.

## Contexto e objetivo

O projeto canal-curiosidades usa um protótipo próprio (`bun run kv`, arquivos `.kv`) que
antecipou a ideia do agentrec: esquema no arquivo e operações em vez de ler o arquivo inteiro.
Para usar o agentrec nesse projeto, e substituir o protótipo, faltam recursos que as skills de
lá usam em quase toda consulta ou escrita:

- OU entre valores do mesmo campo: `--onde area=visual,camera`;
- comparação inclusiva: `--onde "idade<=30"`;
- gravar um registro pela chave sem saber se ele já existe (`set`, que cria ou altera).

Objetivo: acrescentar os operadores `in`, `nin` (não está em), `>=` e `<=` aos filtros e uma operação nova,
`upsert`, com o mesmo comportamento na CLI e no servidor MCP.

## Regras de negócio

### Operadores de filtro

- RN-1: `in` recebe uma lista de um ou mais valores e casa quando o campo é igual a **algum**
  deles. A igualdade segue o tipo declarado do campo, como no `eq` (número como número, data
  como data). Em campo de lista, casa quando a lista contém algum dos valores.
- RN-2: `nin` casa quando o campo não é igual a **nenhum** dos valores. Em campo de lista,
  casa quando a lista não contém nenhum deles. Um registro sem o campo casa, como já acontece
  com `ne`.
- RN-3: Em campo `enum`, cada valor de `in`/`nin` precisa estar entre os permitidos. Se algum
  não estiver, a consulta é recusada com a lista de valores permitidos, como já acontece com
  `eq`/`ne`.
- RN-4: `in`/`nin` com lista vazia é recusado.
- RN-5: `>=` e `<=` comparam como `>` e `<`, pelo tipo declarado, incluindo o valor igual. Em
  campo de lista, casa quando algum item satisfaz. Valor que não é número num campo numérico,
  ou data inválida num campo de data, é recusado, como em `>` e `<`.
- RN-6: Os operadores têm o mesmo nome na CLI e no MCP: `in` e `nin`. Na CLI, os valores vêm
  separados por vírgula (`-w 'Area in visual,camera'`, `-w 'Status nin descartada,hipotese'`);
  espaços em volta de cada valor são ignorados, aspas em volta de cada valor são removidas e `\,`
  representa uma vírgula dentro de um valor. No MCP, o valor é um array; nos outros operadores,
  um array é recusado com a indicação de usar `in`/`nin`.
- RN-7: Os operadores novos aparecem na ajuda da CLI, nas mensagens de operador desconhecido e
  no esquema das ferramentas do MCP.

### Operação `upsert`

- RN-8: `upsert` recebe um registro que inclui o campo-chave. Se não existe registro com essa
  chave, o registro é criado exatamente como no `insert`. Se existe, ele é alterado.
- RN-9: Na alteração, só os campos enviados mudam: cada um substitui o valor atual (uma lista
  enviada substitui a lista inteira) e um campo enviado como nulo (MCP) ou com `--unset` (CLI) é
  removido. Os outros campos ficam como estão. A chave não muda.
- RN-10: O tipo precisa ter `%key`. Sem `%key`, ou sem o valor da chave no registro enviado, a
  operação é recusada com uma mensagem que explica por quê. `%auto` não gera chave no `upsert`.
- RN-11: Um registro expirado ou substituído também é encontrado pela chave e é alterado,
  porque criar outro com a mesma chave violaria `%key`. A resposta avisa que o registro estava
  oculto.
- RN-12: Valem as regras das escritas atuais: o ator é obrigatório, os valores são convertidos e
  validados pelo tipo, campos desconhecidos são recusados, campos de proveniência não podem ser
  escritos, listas aninhadas são recusadas, e se o arquivo resultante violar o esquema nada é
  gravado. Na criação, grava `Created_by`/`Created_at`. Na alteração, grava
  `Updated_by`/`Updated_at`.
- RN-13: A resposta diz qual dos dois aconteceu, com a chave: `inserted <chave>` ou
  `updated <chave>`.
- RN-14: Na CLI, `agentrec upsert ARQUIVO` aceita `-t`, `-s CAMPO=VALOR` (repetível; repetir o
  campo cria uma lista), `--json`, `--unset CAMPO` e `--actor`, com os mesmos códigos de saída das
  outras escritas. No MCP, é a ferramenta `upsert`, com `type`, `record` e `actor`.

## Casos de borda e erros

- `in` com um valor só equivale a `eq`; `nin` com um valor só equivale a `ne`.
- Valor repetido em `in` (`a,a`) não muda o resultado.
- `-w 'Area in'` sem valores, ou só com vírgulas: recusado (RN-4).
- `>=`/`<=` num campo de texto comparam pela ordem do texto, como `>` e `<` já fazem.
- `upsert` que só envia a chave de um registro existente: recusado com "nothing to change", para
  não gravar só a data de alteração.
- `upsert` com o mesmo campo em `-s`/`--json` e em `--unset`: recusado, como no `update`.
- `upsert` de criação que não informa um campo `%mandatory`: recusado pela validação (RN-12).
- `upsert` que tenta mudar a chave: impossível por construção, porque a chave enviada é a que
  identifica o registro.
- Arquivo com vários tipos e sem `-t`/`type`: recusado, como nas outras operações.
- `--json` junto com `-s` no mesmo comando: recusado (antes, `-s` era ignorado sem aviso).

## Critérios de aceite

- CA-1 (RN-1): Dado `%type: Area enum visual camera som`, quando consulto `Area in visual,camera`,
  então vêm os registros com `visual` ou `camera` e nenhum com `som`.
- CA-2 (RN-1): Dado um campo de lista `Tags`, quando consulto `Tags in infra,dados`, então vêm os
  registros cuja lista contém `infra` ou `dados`.
- CA-3 (RN-1): Dado `%type: Idade int`, quando consulto `Idade in 24,48`, então `Idade: 24.0`
  também casa (igualdade numérica).
- CA-4 (RN-2): Quando consulto `Status nin descartada,hipotese`, então não vem registro com
  esses valores e vêm os registros sem `Status`.
- CA-5 (RN-3): Dado o enum de `Area`, quando consulto `Area in visual,xpto`, então a consulta é
  recusada (código 1) e a mensagem lista os valores permitidos.
- CA-6 (RN-4): Quando consulto `Area in` sem valores, ou mando `in` com array vazio no MCP,
  então a consulta é recusada.
- CA-7 (RN-5): Dado `%type: Idade int`, quando consulto `Idade <= 30`, então vêm os registros
  com idade até 30, inclusive 30; com `Idade >= 30`, vêm os de 30 para cima.
- CA-8 (RN-5): Dado `%type: Data date`, quando consulto `Data >= 2026-11-25`, então o registro
  com essa data vem.
- CA-9 (RN-6): Quando consulto `Obs in "a\,b",c`, então o filtro procura os valores `a,b` e `c`.
- CA-10 (RN-6, RN-7): No MCP, `{"field":"Area","op":"in","value":["visual","camera"]}` dá o
  mesmo resultado que a CLI, e o esquema da ferramenta lista `in`, `nin`, `gte` e `lte`.
- CA-11 (RN-8, RN-13): Dado um tipo com `%key: Id` sem o registro `x1`, quando faço upsert de
  `Id=x1`, então o registro é criado com `Created_by`/`Created_at` e a resposta é
  `inserted x1`.
- CA-12 (RN-9, RN-13): Dado `x1` com `Status=a` e `Obs=o`, quando faço upsert de `Id=x1 Status=b`,
  então `Status` vira `b`, `Obs` continua `o`, o registro ganha `Updated_by`/`Updated_at` e a
  resposta é `updated x1`.
- CA-13 (RN-9): Quando faço upsert de `x1` com `Tags=[c]` e `--unset Obs`, então `Tags` passa a
  ser só `c` e `Obs` é removido.
- CA-14 (RN-10): Num tipo sem `%key`, ou sem o valor da chave, o upsert é recusado e nada é
  gravado.
- CA-15 (RN-11): Dado `x1` expirado, quando faço upsert de `x1`, então ele é alterado (não há
  registro duplicado) e a resposta avisa que ele estava oculto.
- CA-16 (RN-12): Quando o upsert envia um valor fora do enum, um campo desconhecido ou nenhum
  ator, então nada é gravado e o código de saída é 1.
- CA-17 (RN-14): Pelo MCP, a ferramenta `upsert` existe e produz o mesmo arquivo que a CLI para
  a mesma entrada.

## Fora do escopo

- OU entre campos diferentes (`A = x` OU `B = y`).
- Os recursos específicos do protótipo `.kv`: `--perto` (registro mais próximo por entidade),
  o campo derivado `ent` e a escrita condicional `--se campo=valor`.
- `upsert` de vários registros numa chamada só.
- A migração dos arquivos do canal-curiosidades, que será outra tarefa.

## Perguntas em aberto

Nenhuma.

## Rastreabilidade

| Regra | Critério | Teste |
|---|---|---|
| RN-1 | CA-1 | `internal/query/query_test.go` › `TestOperators` (`Env in [dev prod]`, `Env in [prod]`) |
| RN-1 | CA-2 | `internal/query/query_test.go` › `TestOperators` (`Tags in [data nope]`) |
| RN-1 | CA-3 | `internal/query/query_test.go` › `TestOperators` (`Port in ["0443", 80]`) |
| RN-2 | CA-4 | `internal/query/query_test.go` › `TestOperators` (`Tags nin [infra]` casa o registro sem `Tags`); `internal/mcp/server_test.go` › `TestTools` (`nin`) |
| RN-3 | CA-5 | `internal/query/query_test.go` › `TestCompileErrors` (`"xpto" is not allowed`, valor vazio em `ne` e `in`); `internal/mcp/server_test.go` › `TestTools` |
| RN-4 | CA-6 | `internal/query/query_test.go` › `TestCompileErrors` (array vazio), `TestParseCLI` (`Area in`, `Area in ,`); `internal/cli/cli_test.go` › `TestEndToEnd`; `internal/mcp/server_test.go` › `TestTools` (array vazio) |
| RN-5 | CA-7, CA-8 | `internal/query/query_test.go` › `TestOperators` (`Port gte/lte`, `Due gte/lte`, lista), `TestCompileErrors` (número e data inválidos); `internal/cli/cli_test.go` › `TestEndToEnd` (`Id <= t1`) |
| RN-6 | CA-9 | `internal/query/query_test.go` › `TestParseCLI` (`Obs in "a\,b",c`, `Area in "visual","camera"`, `Text = a,b` não divide), `TestCompileErrors` (array em `eq`); `internal/mcp/server_test.go` › `TestTools` (array em `eq`) |
| RN-6, RN-7 | CA-10 | `internal/mcp/server_test.go` › `TestTools` (esquema com `in`/`nin`/`gte`/`lte`/`array`; `in` com array); `internal/cli/cli_test.go` › `TestEndToEnd` (ajuda e mensagem de operador desconhecido) |
| RN-8, RN-13 | CA-11 | `internal/ops/ops_test.go` › `TestUpsert` (criação) |
| RN-9, RN-13 | CA-12 | `internal/ops/ops_test.go` › `TestUpsert` (alteração mantém os outros campos) |
| RN-9 | CA-13 | `internal/ops/ops_test.go` › `TestUpsertEdges` (lista substituída, `null` remove) |
| RN-10 | CA-14 | `internal/ops/ops_test.go` › `TestUpsert` (sem chave, chave com dois valores), `TestUpsertEdges` (sem `%key`, `%auto`, arquivo vazio) |
| RN-11 | CA-15 | `internal/ops/ops_test.go` › `TestUpsertEdges` (registros expirado e substituído alterados, sem duplicata) |
| RN-12 | CA-16 | `internal/ops/ops_test.go` › `TestUpsert` (enum, campo desconhecido, sem ator, obrigatório na criação, arquivo inalterado); `internal/cli/cli_test.go` › `TestEndToEnd` (código 1 sem ator e com campo desconhecido) |
| RN-14 | CA-17 | `internal/cli/cli_test.go` › `TestEndToEnd` (passos `upsert`, `--unset`, `--json` com `-s` recusado); `internal/mcp/server_test.go` › `TestUpsert` (mesmo arquivo que `store.Write` + `ops.Upsert`, o caminho da CLI depois do parse das flags) |

Também coberto: normalização da chave pelo tipo (D-5) em `TestUpsertEdges`, e "nothing to change"
em `TestUpsert`.

Limitação conhecida, fora desta spec: quando o próprio `upsert` (ou `update`) torna o registro
expirado, a resposta não avisa que ele passou a ficar oculto; o aviso da RN-11 só aparece quando
o registro já estava oculto antes da escrita.
