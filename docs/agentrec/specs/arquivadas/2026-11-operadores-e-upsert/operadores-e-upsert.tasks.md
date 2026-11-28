# Tarefas: operadores `in`, `nin`, `>=`, `<=` e operação `upsert`

> Status: **aprovadas** em 2026-11-28. Spec: [operadores-e-upsert.spec.md](operadores-e-upsert.spec.md) ·
> Plano: [operadores-e-upsert.plan.md](operadores-e-upsert.plan.md).

## Onde parei
- Última tarefa concluída: 10 (spec fechada e arquivada).
- Próxima ação: nenhuma; a migração do canal-curiosidades é outra tarefa.
- Notas:
  - Tarefa 4: `-w 'Area in'` sem valor cai na mensagem genérica "operator in needs a value" do
    parser; `-w 'Area in ,'` dá "needs at least one value". Os dois recusam, como pede o CA-6.
  - Tarefa 8: o CA-17 compara o arquivo gravado pela ferramenta MCP com o gravado por
    `store.Write` + `ops.Upsert`, o mesmo caminho da CLI, ignorando só as datas de proveniência.
    O pacote `mcp` não pode importar `cli` (ciclo).

## Tarefas
- [x] 1. `gte`/`lte` no filtro: `Ops`, `cliOps` (`>=`, `<=`, `gte`, `lte`), `Compile` e `match`
  (cobre RN-5; D-3)
  - Verificação: `go test ./internal/query` com casos de `int` (30 entra em `<= 30` e em `>= 30`),
    de `date` (CA-7, CA-8), de lista (algum item satisfaz) e de valor não numérico recusado.
- [x] 2. `in`/`nin` no filtro: `values` em `compiled`, igualdade tipada por valor, enum conferido
  em cada valor, lista vazia recusada e escalar aceito como lista de um item (cobre RN-1 a RN-4;
  D-1, D-4)
  - Verificação: `go test ./internal/query` com CA-1 a CA-6, incluindo campo de lista, registro
    sem o campo em `nin` e `Idade in 24,48` casando `24.0`.
- [x] 3. `ParseCLI`: valores de `in`/`nin` separados por vírgula, com espaços aparados e `\,`
  literal; ajuda das condições e mensagem de operador desconhecido atualizadas (cobre RN-6,
  RN-7; D-2)
  - Verificação: testes de `ParseCLI` (CA-9; `Area in` sem valor recusado); um `-w 'Texto = a,b'`
    continua sendo um valor só; passos novos em `cli_test.go` com `in`, `nin` e `<=`.
- [x] 4. MCP: `where[].value` aceita `string | number | boolean | array` e o enum de `op` lista os
  operadores novos (cobre RN-6, RN-7)
  - Verificação: `go test ./internal/mcp` com o esquema contendo `in`, `nin`, `gte` e `lte`, e
    uma chamada de `query` com `in` em array dando o mesmo resultado da CLI (CA-10).
- [x] 5. Extrair `prepareChanges`/`applyChanges` do `update`, sem mudar o comportamento (D-6)
  - Verificação: `go test ./...` passa sem alterar nenhum teste existente.
- [x] 6. `ops.Upsert`: busca pela chave normalizada em todos os registros, criação pelo `insert`,
  alteração pelo `set`, "nothing to change", aviso de registro oculto, respostas
  `inserted`/`updated` (cobre RN-8 a RN-13; D-5, D-6)
  - Verificação: `go test ./internal/ops` com CA-11 a CA-16, incluindo tipo sem `%key`, chave
    ausente, `%auto` não gerando chave, registro expirado e arquivo inalterado após falha.
- [x] 7. Comando `upsert` na CLI: `-t`, `-s`, `--json`, `--unset` (nulo no registro) e `--actor`;
  `-s` e `--unset` no mesmo campo recusados (cobre RN-14; D-7, D-8)
  - Verificação: passos em `cli_test.go` para criar, alterar, `--unset` e erro sem ator (código 1).
- [x] 8. Ferramenta `upsert` no MCP, com descrição para o modelo (cobre RN-14)
  - Verificação: `go test ./internal/mcp` com criação e alteração, e o arquivo final igual ao
    produzido pela CLI para a mesma entrada (CA-17).
- [x] 9. Documentação: `docs/agentrec/operacoes.md` (oito operações, tabela de operadores,
  exemplos da CLI) e a frase "sete operações" do `README.md` e do `index.md`, se houver
  - Verificação: os exemplos da documentação rodados à mão contra um arquivo de teste.
- [x] 10. Fechamento: rastreabilidade RN/CA → teste na spec, revisão contra a spec com
  subagente, proposta de promoção para a doc viva e arquivamento da pasta.
  - Verificação: tabela completa; nenhuma RN sem teste ou justificativa.

Commits sugeridos (um por etapa, cada um compilando sozinho): tarefas 1–4 (operadores),
5–8 (`upsert`), 9 (docs), 10 (fechamento da spec).
