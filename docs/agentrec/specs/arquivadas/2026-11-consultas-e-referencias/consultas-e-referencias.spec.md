# Agregações, referências entre arquivos e expansão

> Status: **aprovada** em 2026-11-28 (o usuário delegou as decisões; ver o plano).

## Contexto e objetivo

A v0.1.0 responde bem a "quais" e "quantos", mas ainda deixa para o agente o trabalho em que o
benchmark mostrou mais erro: calcular sobre vários registros (média, soma, por grupo) e juntar
registros ligados por referência. As referências também só funcionam dentro do mesmo arquivo,
enquanto um projeto real (o piloto canal-curiosidades) tem dados ligados em arquivos diferentes:
aprendizados apontam para leituras e para canais.

Objetivo: acrescentar agregações, expansão de referências e referências entre arquivos, e
corrigir a comparação de chaves numéricas, mantendo todo arquivo válido para o GNU recutils.

Uma segunda spec, `listas-e-objetos`, cobre listas declaradas e objetos no JSON.

## Regras de negócio

### Agregações

- RN-1: A operação nova `aggregate` calcula métricas sobre os registros que satisfazem as
  condições (mesmos filtros e mesmas regras de ocultos de `query`). Métricas: `count`
  (registros), e `sum`, `avg`, `min` e `max` sobre um campo.
- RN-2: `sum` e `avg` exigem campo numérico (tipo `int`, `real` ou `range` declarado, ou
  inferido como número dos dados); em outro campo, a operação é recusada. `min` e `max` comparam
  pelo tipo do campo (número, data ou texto).
- RN-3: Um registro sem o campo, ou com valor que não pode ser lido no tipo, não entra na métrica
  daquele campo. Em campo de lista, cada item entra.
- RN-4: Com `group_by` (um ou mais campos), as métricas são calculadas por combinação de valores
  desses campos. Um registro sem o campo entra no grupo de valor vazio. Em campo de lista, o
  registro entra em um grupo para cada item.
- RN-5: O resultado sai em `recview` (padrão), `json` ou `rec`, uma linha por grupo, com as
  colunas dos campos de grupo seguidas das métricas, nomeadas `count`, `sum(Campo)`,
  `avg(Campo)`, `min(Campo)` e `max(Campo)`. Os grupos saem ordenados pelos valores de grupo, ou
  por uma coluna do resultado com `sort` (`-coluna` para decrescente), e `limit` limita os
  grupos.
- RN-6: `avg` sai com no máximo 4 casas decimais; métrica sem nenhum valor sai vazia.

### Expansão de referências

- RN-7: `query` aceita `expand` com campos de referência (tipo `rec` ou `%agentrec_ref`). Os
  registros referenciados pelos registros mostrados entram no resultado: no `json`, cada valor do
  campo vira o objeto do registro referenciado; no `recview` e no `rec`, os registros
  referenciados aparecem depois da tabela principal, uma tabela por tipo, sem repetição.
- RN-8: Uma referência que não existe, ou que aponta para um arquivo que não pode ser lido,
  continua como o valor original (sem objeto) e não interrompe a consulta. `expand` num campo
  que não é referência é recusado, e um campo expandido precisa estar em `fields` quando há
  projeção.
- RN-9: A expansão é de um nível: as referências dos registros expandidos não são seguidas.

### Referência entre arquivos

- RN-10: O descritor `%agentrec_ref: Campo arquivo.rec Tipo` declara que o campo referencia a
  chave dos registros do tipo `Tipo` no arquivo indicado, com caminho relativo ao arquivo que tem
  o descritor. `Tipo` pode ser omitido quando o outro arquivo tem um tipo só.
- RN-11: A validação confere que cada valor do campo existe como chave no outro arquivo, como já
  faz com `%type: Campo rec Tipo`. Se o outro arquivo não existe ou não tem o tipo com `%key`, o
  problema é um aviso ("reference not checked"), não erro.
- RN-12: O GNU recutils ignora o descritor; o arquivo continua válido para ele.

### Chave comparada pelo tipo

- RN-13: Em campo-chave de tipo numérico, valores com a mesma leitura numérica (`01` e `1`,
  `2.0` e `2`) são a mesma chave: a validação acusa a duplicata, e `upsert`, `Supersedes` e a
  verificação de referências comparam pela leitura numérica. No `group_by`, valores de campo
  numérico também agrupam pela leitura numérica.

## Casos de borda e erros

- `aggregate` sem métrica: usa `count`.
- `sum` sobre campo de texto: recusado, citando o tipo do campo.
- `group_by` por campo desconhecido, métrica sobre campo desconhecido ou métrica inválida
  (`median:X`): recusado com a lista do que é aceito.
- `aggregate` sem registros: zero grupos (sem `group_by`, uma linha com `count` 0).
- `expand` de referência para um registro expirado ou substituído: o registro é expandido mesmo
  assim (é o que a referência aponta).
- `%agentrec_ref` para o próprio arquivo: aceito, equivale a `%type: Campo rec Tipo`.
- `%agentrec_ref` com caminho absoluto: aceito.
- `NaN` e infinitos são valores ilegíveis para as métricas (RN-3).
- `sum` de inteiros é exato (sem passar por ponto flutuante); `sum` de reais é arredondado a
  10 casas; no `json`, `min`/`max` saem como o valor gravado e toda métrica vazia sai `null`.

## Critérios de aceite

- CA-1 (RN-1, RN-4, RN-5): Dado leituras com `Canal` e `Ficaram`, quando agrego `count` e
  `avg:Ficaram` por `Canal`, então sai uma linha por canal com a contagem e a média certas.
- CA-2 (RN-2): `sum` sobre um campo de texto é recusado (código 1).
- CA-3 (RN-3): Registros sem `Ficaram` contam no `count` mas não na média.
- CA-4 (RN-4): Agrupar por `Tags` (lista) põe o registro com `infra;dados` nos dois grupos.
- CA-5 (RN-5): `sort: -avg(Ficaram)` e `limit: 1` devolvem só o grupo de maior média.
- CA-6 (RN-6): A média de 1, 2 e 2 sai `1.6667`.
- CA-7 (RN-7): `query --expand Testes --format json` traz em `Testes` os objetos das leituras.
- CA-8 (RN-7): No `recview`, a tabela das leituras referenciadas aparece depois da principal,
  sem repetir uma leitura citada por dois registros.
- CA-9 (RN-8): Uma referência inexistente fica como texto; `expand` num campo comum é recusado.
- CA-10 (RN-10, RN-11): `%agentrec_ref: Origem canais.rec Canal` com uma origem inexistente dá
  erro no `validate`; com o arquivo `canais.rec` ausente dá aviso.
- CA-11 (RN-10, RN-7): `expand` segue `%agentrec_ref` para o outro arquivo.
- CA-12 (RN-12): Um arquivo com `%agentrec_ref` passa no `recfix` do GNU.
- CA-13 (RN-13): Com `%key: Id` e `%type: Id int`, `Id: 01` e `Id: 1` dão erro de chave
  duplicada; `upsert` de `1` altera o registro `01`.
- CA-14 (RN-1): `aggregate` existe na CLI e no MCP com o mesmo resultado.

## Fora do escopo

- Listas declaradas e objetos no JSON (spec `listas-e-objetos`).
- Cache de leitura (decisão do usuário: a leitura do arquivo inteiro fica como está).
- Expansão em mais de um nível e referência reversa como operação (a reversa já se faz com
  `-w 'Campo has CHAVE'` no tipo que referencia).
- OU entre campos diferentes.
- Mediana, percentis e métricas sobre datas além de `min`/`max`.

## Perguntas em aberto

Nenhuma.

## Rastreabilidade

| Regra | Critério | Teste |
|---|---|---|
| RN-1, RN-4, RN-5 | CA-1 | `internal/ops/aggregate_test.go` › `TestAggregate` (count e avg por Canal) |
| RN-2 | CA-2 | `TestAggregateErrors` (`sum:Canal`); `internal/cli/cli_test.go` › `TestEndToEnd` (código 1); `TestAggregateReviewFixes` (campo numérico inferido) |
| RN-3 | CA-3 | `TestAggregate` (registro sem Ficaram); `TestAggregateReviewFixes` (`+Inf` ilegível) |
| RN-4 | CA-4 | `TestAggregate` (group_by por lista, dois campos de grupo); `TestAggregateReviewFixes` (`01` e `1` no mesmo grupo) |
| RN-5 | CA-5 | `TestAggregate` (`-avg(Ficaram)` + limit); `TestAggregateReviewFixes` (`-G`) |
| RN-6 | CA-6 | `TestAggregate` (`1.6667`, métrica vazia); `TestAggregateReviewFixes` (`null`, soma exata, `0.3`) |
| RN-7 | CA-7, CA-8 | `internal/ops/refs_test.go` › `TestExpand` (json, recview sem repetição, rec); `TestExpandReviewFixes` (auto-referência na mesma tabela, listas no objeto, substituído expandido) |
| RN-8 | CA-9 | `TestExpand` (referência inexistente como texto, campo comum recusado, arquivo ilegível como texto, projeção) |
| RN-9 | — | Por construção: `expand` só percorre os registros da tabela principal (`internal/ops/expand.go`); a saída de `TestExpand` mostra os registros expandidos sem segunda expansão. |
| RN-10, RN-11 | CA-10 | `TestExternalRefsValidate` (erro, aviso com arquivo ausente, tipos, auto-referência em escrita); `TestExpandReviewFixes` (caminho absoluto, symlink); `cli_test.go` › `TestEndToEnd`; `internal/mcp/server_test.go` › `TestExpandAndRefs` |
| RN-7, RN-10 | CA-11 | `TestExpand` (Origem em `canais.rec`); `TestExpandAndRefs` (MCP) |
| RN-12 | CA-12 | `refs_test.go` › `TestExternalRefGNU` (roda onde o `recfix` está instalado, como no CI) |
| RN-13 | CA-13 | `internal/schema/schema_test.go` › `TestKeyNorm`; `ops_test.go` › `TestUpsertEdges`, `TestSupersedesNumericKey` |
| RN-1 | CA-14 | `internal/mcp/server_test.go` › `TestTools` (aggregate pelo MCP); `cli_test.go` › `TestEndToEnd` (aggregate pela CLI). As duas interfaces chamam `ops.Aggregate`. |

## Limitações conhecidas

- Um erro de referência que já existia num registro bloqueia escritas **nesse** registro, mesmo
  sem tocar o campo (escritas em outros registros passam). Isso já valia para `%type rec` antes
  desta spec: a identidade do erro inclui o conteúdo do registro, que muda com a proveniência.
  Com `%agentrec_ref`, apagar uma chave no outro arquivo trava os registros que a citam até a
  referência ser corrigida.
- `%agentrec_ref` pode apontar para qualquer caminho legível, inclusive fora dos arquivos
  servidos pelo MCP; o caminho é definido por quem escreve o arquivo.
- O erro de referência num item que não é o primeiro de uma lista aponta a linha do primeiro
  item (comportamento anterior).
