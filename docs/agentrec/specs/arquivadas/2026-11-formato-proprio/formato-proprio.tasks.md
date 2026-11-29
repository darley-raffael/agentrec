# Tarefas: Formato próprio (.arec)

> Status: **aprovado** em 2026-11-29 (o usuário autorizou seguir até o fim sem paradas). Plano:
> [formato-proprio.plan.md](formato-proprio.plan.md).

## Onde parei

- Última tarefa concluída: 18 (spec arquivada).
- Próxima ação: release 0.4.0, depois da decisão do usuário sobre o CA-17.
- Em aberto: CA-17 não atendido à risca (ver tarefa 15), decisão do usuário.
- Em aberto: nada.
- Linha de base: 109 testes e fuzz (`go test ./... -list .`) antes da troca. Os testes GNU
  removidos serão listados na tarefa 13.

## Tarefas

### Etapa 1: pacote `internal/arec` (commit 1)

- [x] 1. Leitura de linhas e cabeçalho: `%agentrec N`, árvore de `Node` com propriedades
  indentadas e bloco aninhado (`values`), comentários e linhas em branco. Também os erros que
  impedem a leitura (sem `%agentrec`, versão maior). (cobre RN-1, RN-3, RN-4, RN-12, RN-13,
  RN-15)
  - Verificação: `go test ./internal/arec` com o cabeçalho dos dois exemplos da spec lidos como
    árvore.
- [x] 2. Registros: as formas da RN-7 (valor, `|`, lista `- `), linha em branco no bloco (RN-9),
  linhas `@` no fim (RN-11), campo repetido, tab e linha indentada solta. Os erros que não
  impedem a leitura vão para `Document.Issues`. (cobre RN-6 a RN-11)
  - Verificação: testes por forma e por erro, com a linha certa na mensagem.
- [x] 3. Escrita: `Bytes()` preservando o que não mudou (cabeçalho e blocos) e a forma canônica
  dos blocos alterados (`|` para multilinha ou espaço nas pontas, lista em bloco, `@` por
  último). Também `Set`/`Append`/`Remove`/`InsertAfter`/`Clone`/`NewRecord` e a posição de campo
  novo pela ordem das declarações (D-5). (cobre RN-34; D-4, D-5)
  - Verificação: ida e volta idêntica com CRLF, comentários e formatação manual; `Set` num
    registro não muda os outros; fuzz `FuzzRoundTrip` rodando 30 s sem falha.
  - Resultado: `FuzzRoundTrip` (45 s) e `FuzzValue` (30 s) sem falha. O fuzz mostrou que o bloco
    `|` não protege espaços nas pontas: o `|` ficou só para multilinha (spec RN-34 ajustada), e
    um texto multilinha terminado em linha vazia é recusado na escrita.

### Etapa 2: legado para o import (commit 2)

- [x] 4. `internal/legacy`: cópia só de leitura do parser `rec` e da leitura dos descritores
  (`%type`, `%mandatory`, `%unique`, `%singular`, `%key`, `%sort`, `%doc`, `%auto`,
  `%agentrec_list/type/ref/derive/doc/expires/supersedes/nested`, nomes padrão de proveniência),
  devolvendo uma estrutura simples para o import. Sem escrita e sem validação. (prepara RN-36 a
  RN-39; D-2)
  - Verificação: `go test ./internal/legacy` lendo os `.rec` de `testdata` e os do piloto
    (cópias).
  - Resultado: cópia de `rec` (sem a escrita) e de `schema` (compile e tipos; de `validate.go`
    ficou só o `Issue`). Os `.rec` do piloto são conferidos na tarefa 16.

### Etapa 3: troca da base (commit 3, só compila no fim)

- [x] 5. `schema`: `FieldDef`, tipos novos (D-9), compilação do cabeçalho (diretivas, opções,
  propriedades, `values`, `record`/`file`, `broken`, `derive`, `role`, `auto`), arquivo aberto
  (RN-17), inferência para o `describe` e erros de esquema dos casos de borda. (cobre RN-2,
  RN-12 a RN-18, RN-20, RN-21, RN-24, RN-27 a RN-29)
  - Verificação: `go test ./internal/schema` com o exemplo da spec válido e um caso por erro de
    esquema.
- [x] 6. `schema` validate: tipos, `required`, `unique`, chave, campos não declarados, listas,
  referências `record`/`file` com `warn`, derivados gravados, `supersedes` (ciclos), `@` com data
  inválida e `enum` com NFC (D-7). (cobre RN-16, RN-18, RN-21, RN-24, RN-25, RN-28, RN-30,
  RN-31)
  - Verificação: testes de validação portados de `schema`, `ops/refs` e `ops/docs`, mais o CA-9
    (`origem` com canal, estudo e valor quebrado).
- [x] 7. `agent`: `@created`/`@updated` (ator sem espaço), expiração e substituição por `role`.
  Campos virtuais `@created`, `@created_by`, `@updated` e `@updated_by` no `schema.Values`.
  (cobre RN-29 a RN-33)
  - Verificação: testes de proveniência, expiração e substituição portados (CA-12, CA-13).
- [x] 8. `query` e `render`: vírgula decimal nos operadores de um valor (D-6), campos `@`
  virtuais, lista sempre como lista, `nested` removido. (cobre RN-19, RN-21, RN-32)
  - Verificação: `go test ./internal/query ./internal/render` portados, mais o `-w 'ficaram >
    72,5'`.
- [x] 9. `ops`: porta para `arec`/`FieldDef`; `Request.Type` removido; escrita com vírgula
  decimal, divisão de `-s a,b` em listas, recusa de item com quebra de linha, `auto`, `%allowed`
  automático removido; `describe` com o esquema novo (RN-41); `expand` só com destinos `record`.
  (cobre RN-17, RN-19, RN-21 a RN-23, RN-26, RN-34, RN-35, RN-41)
  - Verificação: `go test ./internal/ops` portado, sem perder nenhum teste que não seja GNU.
- [x] 10. `store`: só `.arec`, com o erro que aponta o `import` (RN-5); `insert` em arquivo
  inexistente cria `%agentrec 1`. (cobre RN-1, RN-5)
  - Verificação: CA-1 em teste.
- [x] 11. `cli` e `mcp`: `-t` oculto com erro (D-8), parâmetro `type` removido das ferramentas,
  textos de ajuda e instruções. (cobre RN-40)
  - Verificação: CA-2 em teste de ponta a ponta; `TestTools` do MCP portado.
- [x] 12. Remover `internal/rec`, os testes GNU e o `testdata` em `.rec` que não serve de entrada
  para o import. Converter `testdata/memoria.rec` para `.arec`. `perf_test` (10 mil registros)
  no mesmo limite.
  - Verificação: `go vet ./... && go test ./...` passam. A contagem de testes é a linha de base
    menos os testes GNU listados aqui, mais os novos.
  - Resultado: 110 testes e fuzz (linha de base: 111 com os 3 do binwatch da 0.3.2). Saíram 34:
    - 5 de compatibilidade GNU: `TestGNUCompat`, `TestGNUValueSemantics`, `TestAgentFieldsGNU`,
      `TestExternalRefGNU`, `TestListsNestedGNU`;
    - 11 do pacote `rec`, cobertos pelos novos do `arec` (`TestForms`, `TestPreservation`,
      `TestSyntaxIssues`, `TestSetOrder`, `TestNewAndInsert`, `TestNoFinalNewline`, fuzz);
    - os de recursos que mudaram de forma, com substituto: listas numa linha e `TestSplitItems`
      → `TestListRead/Write/Aggregate`; `TestInvalidSort*` → `TestSortDirectives`;
      `TestNested` → `TestObjectsAreFlattened`; `TestTypeRequired` → `TestTypeFromFileName` e
      o `-t` no teste da CLI; `TestSyntaxErrorBlocksWrite` → `TestNotArecRefused`;
      `TestExpandReviewFixes` → `TestExpandSeveralTargets`; `TestCompileDescriptors` →
      `TestCompileExample`/`TestHeaderErrors`;
    - os de recursos removidos: `TestProhibit` e `TestAllowedGetsProvenance` (no lugar,
      `TestProvenanceNeedsNoDeclaration`).
    - `perf_test` (10 mil registros) passa no limite de 500 ms.

### Etapa 4: import (commit 4)

- [x] 13. `import` de `.rec` via `legacy`: conversão da RN-37, `--type` obrigatório com vários
  tipos, avisos da RN-38 (inclusive `%agentrec_nested`) e caminhos `.rec` em referências
  convertidos para `.arec` (RN-39). CSV, JSON e JSONL gravam `.arec` com `%field` e os tipos novos
  (D-13). (cobre RN-36 a RN-39)
  - Verificação: testes do importer portados, mais um `.rec` com todos os descritores do agentrec,
    convertido e validado.
  - Resultado: feita junto com a etapa 3 (commit 3), porque a fixture `testdata/memoria.arec`
    dos testes é gerada pelo import do antigo `memoria.rec` (agora em `testdata/rec/`). O import
    passou a ler `--type` como seleção do tipo do recfile, e o nome do tipo de CSV/JSON vem do
    `-o` ou do arquivo de origem quando não há `--type`.

### Etapa 5: CI (commit 5)

- [x] 14. `ci.yml` sem a instalação do recutils. Conferir que o `release.yml` não depende dele.
  - Verificação: CI verde na branch.
  - Resultado: o fuzz do CI passou para o `arec` (`FuzzRoundTrip` e `FuzzValue`); o `release.yml`
    e o `.goreleaser.yaml` não citam o recutils.

### Etapa 6: medições (commit 6)

- [x] 15. Benchmark: formato `arec` em `benchmark/bench/formats.py`, rodando a fase 0 (tokens e
  diff) para `benchmark/results/phase0-arec.md`. (cobre CA-17; D-12)
  - Verificação: o diff do `.arec` não tem mais linhas alteradas que o do `.rec` em nenhum
    dataset. Os tokens ficam registrados.
  - Resultado: **não atendido à risca** (`benchmark/results/phase0-arec.md`). Alterações de
    campo têm diff idêntico; cada registro inserido ou removido com lista tem uma linha a mais (o
    cabeçalho do bloco), o que dá +2 a +6 linhas nos datasets com listas. Tokens: +0% a +4%.
    Decisão pendente com o usuário: aceitar e revisar o CA-17, ou rever "lista sempre em bloco".
- [x] 16. Piloto: `import` das cópias dos três `.rec` na pasta de rascunho, com `validate`,
  comparação de contagem e de valores por chave, e consultas do dia a dia (`status =
  testada-falhou`, `--nearest idade=24 --per video`, `expand testes`). (cobre CA-15; D-11)
  - Verificação: relatório da comparação na resposta. O projeto piloto não é alterado.
  - Resultado: os três arquivos convertem e passam no `validate` (o único aviso, `origem` =
    `primeiros-3s`, já existia no `.rec`). Comparados com o binário 0.3.2: mesmos registros,
    mesmos valores por chave e mesma proveniência (0 diferenças em 83 registros). As consultas
    `status = testada-falhou`, `--nearest idade=24 --per video`, `--expand testes` e `--sort
    -ficaram` dão a mesma saída. A comparação mostrou que o import gravava os campos na ordem de
    aparição nos dados; passou a usar a ordem dos descritores (`%allowed`).

### Etapa 7: fechamento (commit 7)

- [x] 17. Doc viva: reescrever `formato.md` e `recursos-de-agente.md`, ajustar `operacoes.md`,
  `index.md`, `desenvolvimento.md` e o README (exemplos `.arec`, sem `-t`, guia de migração com o
  `import`). CHANGELOG 0.4.0 com a mudança incompatível em destaque.
  - Verificação: `grep -rn "%agentrec_\|recfix\|GNU" docs/agentrec/*.md README.md` só encontra
    menções históricas ou de migração.
  - Resultado: `formato.md` e `recursos-de-agente.md` reescritos; `operacoes.md` com a seção
    "Importar" (migração de `.rec`); README com exemplo e "Vindo da 0.3"; CHANGELOG 0.4.0. Os
    exemplos do README e do `formato.md` passam no `validate`.
- [x] 18. Revisão contra a spec por subagente sem contexto, correções, tabela de rastreabilidade
  na spec e arquivamento em `specs/arquivadas/2026-11-formato-proprio/`.
  - Verificação: cada RN e cada CA tem teste ou justificativa na tabela.
  - Resultado: a revisão achou 7 bugs, 10 problemas menores e 3 de documentação; os principais:
    - um registro com erro de sintaxe era reescrito perdendo as linhas puladas (agora a escrita é
      recusada);
    - listas de uma linha e itens vazios não eram normalizados na escrita;
    - o nome do cliente MCP com espaço impedia escritas;
    - `..` passava em campo com `broken: warn`;
    - o import quebrava com `%doc` de várias linhas e com proveniência fora de RFC 3339.
    Todos corrigidos com teste, exceto: comentários dentro de um registro vão para o início dele
    no import (documentado) e a expiração só com data, que já era inválida na 0.3 (o import
    avisa). As decisões estão em D-14 do plano; a RN-34 foi revisada (ordem alfabética para
    campos não declarados).
