# Plano: operadores `in`, `nin`, `>=`, `<=` e operação `upsert`

> Status: **aprovado** em 2026-11-28. Spec: [operadores-e-upsert.spec.md](operadores-e-upsert.spec.md).

## Abordagem

Os operadores novos entram no compilador de filtros (`internal/query`), que já é compartilhado
pela CLI e pelo MCP. Assim, `query`, `count`, `update` e `delete` passam a aceitá-los sem
mudança nas operações.

O `upsert` é uma operação nova em `internal/ops`. Ela procura o registro pela chave: se não
achar, delega ao `insert` atual; se achar, aplica a mesma lógica de `set` do `update` a esse
único registro. Para não duplicar código, a preparação e a aplicação das mudanças do `update`
saem para funções auxiliares usadas pelas duas operações. A CLI e o MCP só ganham o comando e a
ferramenta que chamam `ops.Upsert`.

## Arquivos/módulos afetados

| Arquivo | Mudança |
|---|---|
| `internal/query/query.go` | Operadores `in`, `nin`, `gte` e `lte` em `Ops`, `cliOps`, `Compile` e `match`; `ParseCLI` divide os valores de `in`/`nin` por vírgula |
| `internal/query/query_test.go` | Casos dos operadores novos |
| `internal/ops/ops.go` | `Upsert`; funções auxiliares extraídas do `update` |
| `internal/ops/ops_test.go` | Casos do `upsert` |
| `internal/cli/cli.go` | Comando `upsert`; textos de ajuda das condições |
| `internal/cli/cli_test.go` | Passos de ponta a ponta |
| `internal/mcp/server.go` | Ferramenta `upsert`; esquema de `value` aceita array; enum de `op` vem de `query.Ops` |
| `internal/mcp/server_test.go` | Ferramenta `upsert` e `in` pelo MCP |
| `docs/agentrec/operacoes.md` | Tabela de operações, tabela de operadores, exemplos da CLI |

## Modelo de dados e contratos

**Condição** (sem mudança de estrutura): `query.Cond{Field, Op, Value any}`.

- Para `in`/`nin`, `Value` é `[]any` (MCP) ou `[]string` (CLI). Um valor escalar é aceito como
  lista de um item.
- Internamente, `compiled` ganha `values []string`, com os valores já normalizados.

**CLI:**

```sh
agentrec query F -w 'Area in visual,camera' -w 'Status nin descartada' -w 'Idade <= 30'
agentrec upsert F [-t T] -s Id=x1 -s Status=b [--unset Obs] [--json '{...}'] [--actor A]
```

**MCP:** a ferramenta `upsert` recebe `{type?, record, actor?}`, igual ao `insert`; `null` em
`record` remove o campo. O `where[].value` passa a aceitar `string | number | boolean | array`
desses tipos.

**Respostas do `upsert`:** `inserted x1`; `updated x1`;
`updated x1 (it was expired or superseded and stays hidden)`.

## Decisões

- D-1: `in`/`nin` reaproveitam a igualdade tipada do `eq` (`compiled.equal`) para cada valor.
  - Alternativas descartadas: transformar `in` em várias condições `eq` combinadas com OU, o que
    exigiria introduzir OU no `Filter`.
  - Motivo: o comportamento fica idêntico ao `eq`/`ne` (números, datas, listas, enum) sem mexer
    na estrutura do filtro.
- D-2: Na CLI, a divisão por vírgula só acontece para `in`/`nin`, respeitando `\,`. Os outros
  operadores continuam recebendo o valor inteiro.
  - Motivo: não muda o significado de nenhuma consulta que já existe.
- D-3: `gte`/`lte` estendem o ramo de `gt`/`lt` em `Compile` (parse do número ou da data) e em
  `match` (usa `cmp`). Na CLI: `>=`, `<=`, `gte` e `lte`.
- D-4: O MCP aceita escalar em `in`/`nin` como lista de um item, em vez de recusar.
  - Motivo: os modelos às vezes mandam `"value": "x"`; recusar só geraria uma volta a mais, e o
    resultado é o mesmo.
- D-5: O `upsert` procura a chave em **todos** os registros do tipo, sem o filtro de expirados e
  substituídos (RN-11). Antes de comparar, o valor da chave enviado é normalizado pelo tipo
  (`convert`), e a comparação é com o texto gravado, como na checagem de `%key`.
  - Alternativas descartadas: buscar com `query.Compile` (`Id eq x`), que aplicaria o filtro de
    ocultos.
- D-6: Na alteração, o `upsert` reaproveita o caminho de `set` do `update`, extraído em
  `prepareChanges` e `applyChanges`. Na criação, chama o `insert` com o mesmo registro, sem os
  campos nulos.
  - Motivo: as regras de escrita (RN-12) ficam num lugar só e não divergem entre as operações.
- D-7: Na CLI, `--unset` do `upsert` vira entradas `nil` em `Request.Record`, e não em
  `Request.Set`. Assim, a operação recebe um único mapa, como no MCP. O conflito entre `-s` e
  `--unset` no mesmo campo é recusado na CLI, como no `update`.
- D-9: Correções da revisão contra a spec (2026-11-28).
  - Na CLI, `in`/`nin` não removem as aspas do valor inteiro antes de dividir; as aspas saem de
    cada item (`'Area in "visual","camera"'`).
  - A checagem de enum confere `value` em `eq`/`ne` e `values` em `in`/`nin`, sem pular o valor
    vazio (antes, `ne ""` num enum passava).
  - Array em operador que não é `in`/`nin` é recusado no `Compile`, com a indicação de usar
    `in`/`nin`; antes virava o texto `[x]` e não casava com nada.
  - `--json` junto com `-s` é recusado na CLI (vale também para o `insert`).
  - Motivo: achados do revisor; os três primeiros eram bugs introduzidos por esta tarefa.
- D-8: O `upsert` não ganha `--include-expired`/`--include-superseded`, já que a busca pela chave
  sempre considera todos os registros (D-5).

## Riscos

- **Chave gravada à mão fora da forma normalizada** (por exemplo, `Id: 01` num campo `int`): o
  `upsert` de `1` não acha o registro e cria outro. A checagem de `%key` compara texto e também
  não acusaria a duplicata. Esse problema já existe para o `insert`; fica registrado, sem
  correção nesta tarefa.
- **Mais uma ferramenta no MCP:** o esquema enviado no início da sessão cresce cerca de 100
  tokens.
- **A extração de funções do `update`** pode mudar a ordem de mensagens de erro. Os testes
  atuais do `update` precisam continuar passando sem alteração.

## Ordem de construção

1. `gte`/`lte` no filtro e na CLI.
2. `in`/`nin` no filtro, com enum, lista vazia e divisão por vírgula na CLI.
3. MCP: esquema do `value` e enum do `op`.
4. Extração de `prepareChanges`/`applyChanges` no `update`, sem mudança de comportamento.
5. `ops.Upsert`.
6. Comando `upsert` na CLI.
7. Ferramenta `upsert` no MCP.
8. Documentação (`operacoes.md`).
