# Escritas condicionais, documentação no esquema e referências que só avisam

> Status: **aprovada** em 2026-11-28 (issues #5, #7, #10 e #11; decisões delegadas ao agente).

## Contexto e objetivo

Issues abertas a partir do uso no projeto piloto:

- #5: `update`/`delete` sem nenhum registro casando sai com código 0, e o agente não percebe que
  a trava otimista ("só mude se ainda for hipótese") falhou;
- #7: o significado de cada valor de `enum` só cabe num comentário `#`, que o `describe` não
  mostra;
- #10: sem `%sort`, o `query` devolve na ordem do arquivo, e o agente precisa lembrar de ordenar
  por data;
- #11: `%agentrec_ref` recusa escritas quando há referências antigas quebradas, o que impede
  adotar referências aos poucos.

## Regras de negócio

### Quantidade esperada (#5)

- RN-1: `update` e `delete` aceitam `expect` (CLI: `--expect N`): a quantidade de registros que
  a operação deve afetar. Se a quantidade for outra, nada é gravado, a operação termina com
  código 2 (conflito) e a mensagem diz quantos registros casaram.
- RN-2: Sem `expect`, nada muda: `0 records updated` continua com código 0.

### Documentação no esquema (#7)

- RN-3: O descritor `%agentrec_doc: Campo texto` documenta um campo, e
  `%agentrec_doc: Campo.valor texto` documenta um valor de `enum`. O `describe` mostra a
  documentação do campo na linha do campo e o significado de cada valor documentado.
- RN-4: Documentar um campo desconhecido, ou um valor que não está no `enum` do campo, é aviso no
  `validate`. O descritor não declara o campo.

### Ordem padrão (#10)

- RN-5: Quando o tipo não tem `%sort` e tem algum campo de data que não seja de proveniência nem
  de expiração, o `describe` diz que os resultados vêm na ordem do arquivo e sugere a ordenação
  (`sort -Campo` para os mais recentes primeiro).
- RN-6: A descrição do parâmetro `sort` no MCP diz qual é a ordem padrão (`%sort` do tipo ou
  ordem do arquivo).

### Referências que só avisam (#11)

- RN-7: `%agentrec_ref: Campo arquivo.rec [Tipo] warn` faz das referências quebradas desse campo
  avisos, e não erros: o `validate` lista cada uma como aviso e as escritas passam. Sem `warn`
  (ou com `error`), vale o comportamento atual.
- RN-8: A palavra de severidade é a última da declaração; um tipo chamado `warn` ou `error` não
  pode ser referenciado com o tipo omitido.

## Casos de borda e erros

- `--expect` negativo ou não numérico: recusado.
- `--expect 0` em `delete`: exige que nada case (útil para conferir que um registro já não
  existe); casando algo, nada é apagado e o código é 2.
- `expect` com registros ocultos (expirados ou substituídos): conta só os afetados; a mensagem
  inclui a dica de ocultos que a operação já dá.
- `%agentrec_doc` sem texto: aviso.
- Campo de data só nos registros (inferido) também conta para a dica de `%sort`.

## Critérios de aceite

- CA-1 (RN-1): `update -w 'Id = x' -w 'Status = hipotese' --set Status=ok --expect 1` com o
  registro já em `ok` sai com código 2, mensagem `expected 1 record(s) to change, 0 matched`, e o
  arquivo não muda; com o registro em `hipotese`, grava e sai com 0.
- CA-2 (RN-1): `delete --expect 2` casando 3 registros não apaga nada e sai com 2.
- CA-3 (RN-1): pelo MCP, `expect` dá o mesmo resultado, com `isError`.
- CA-4 (RN-2): sem `--expect`, `0 records updated` sai com 0.
- CA-5 (RN-3): com `%agentrec_doc: Status situação do teste` e
  `%agentrec_doc: Status.regra confirmada várias vezes`, o `describe` mostra os dois textos.
- CA-6 (RN-4): `%agentrec_doc: Status.xpto ...` e `%agentrec_doc: Nada ...` dão avisos.
- CA-7 (RN-5): um tipo com `%type: Data date` sem `%sort` tem a dica no `describe`; com `%sort` ou
  sem campo de data, não tem.
- CA-8 (RN-7): com `warn`, uma referência quebrada é aviso no `validate` e um `insert` com
  referência quebrada passa; sem `warn`, é recusado.

## Fora do escopo

- Documentar valores de campos que não são `enum`.
- Severidade para `%type: Campo rec Tipo` (mesmo arquivo).

## Perguntas em aberto

Nenhuma.

## Rastreabilidade

| Regra | Critério | Teste |
|---|---|---|
| RN-1 | CA-1, CA-2 | `internal/ops/expect_test.go` › `TestExpect`, `TestExpectHidden`; `internal/cli/cli_test.go` › `TestEndToEnd` (código 2, sucesso, negativo, delete) |
| RN-1 | CA-3 | `internal/mcp/server_test.go` › `TestTools` (delete e update com `expect`, `null` aceito, esquema) |
| RN-2 | CA-4 | `TestExpect` (sem `expect`, `0 records updated`) |
| RN-3 | CA-5 | `internal/ops/docs_test.go` › `TestFieldAndValueDocs`, `TestDocsReviewFixes` (enum por `%agentrec_type`, continuação) |
| RN-4 | CA-6 | `TestFieldAndValueDocs`; `TestDocsReviewFixes` (duplicado, sem texto, campo sem enum, não declara o campo) |
| RN-5, RN-6 | CA-7 | `TestSortHint`; `TestDocsReviewFixes` (expiração e proveniência com nome próprio); a descrição do `sort` no MCP está em `internal/mcp/server.go` (`queryIn`) |
| RN-7, RN-8 | CA-8 | `internal/ops/refs_test.go` › `TestExternalRefWarn`, `TestExternalRefWarnReviewFixes` (`warn warn`, linhas, `recfix`) |
