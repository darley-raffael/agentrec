# Tarefas: Evoluir o esquema por comando

> Status: **concluídas** em 2026-11-29. Spec: [esquema-por-comando.spec.md](esquema-por-comando.spec.md) ·
> Plano: [esquema-por-comando.plan.md](esquema-por-comando.plan.md).

## Onde parei
- Última tarefa concluída: 15 (spec fechada e arquivada; sem commit nem release).
- Em aberto: nada.

## Tarefas
- [x] 1. `arec`: partes do cabeçalho (`Part`) na leitura e na escrita; `writeNode` com valor
  multilinha em bloco `|` (RN-5; D-2)
  - Verificação: todo arquivo de `testdata/` e o corpus do fuzz saem idênticos sem edição;
    cabeçalho com comentários entre diretivas, `doc: |`, CRLF e BOM preservados.
- [x] 2. `arec`: API de edição `Directives`/`SetDirective`/`InsertDirective`/`RemoveDirective`
  (RN-5; D-2)
  - Verificação: alterar, inserir e remover uma diretiva muda só as linhas dela (CA-4 no nível do
    `arec`); `doc` multilinha gravado e relido igual.
- [x] 3. `store`: `Options.DryRun` e `Options.CreateOnly` (RN-3, RN-9; D-3, D-4)
  - Verificação: com `DryRun` o arquivo fica byte a byte igual e a saída é devolvida; com
    `CreateOnly` um arquivo existente (mesmo vazio) é recusado.
- [x] 4. `ops`: `FieldSpec` (JSON com `values`/`record`/`file` em texto ou array, `Node()`,
  `ParseFieldLine`), `SchemaRequest`, despacho `Schema()` com saída e prefixo de simulação;
  `query.Equal` e `schema.PropAllowed` exportados (RN-1 a RN-4, RN-6, RN-8, RN-15; D-1, D-5)
  - Verificação: op desconhecida lista as oito; campo inexistente lista os campos (CA-16).
- [x] 5. `ops`: `init` (RN-9 a RN-14; D-4) — CA-17, CA-18 (parte ops), CA-19
- [x] 6. `ops`: `add-field` com `--after`, `--default` e arquivo sem `%field` (RN-16 a RN-19;
  D-9) — CA-6, CA-7
- [x] 7. `ops`: `set-doc` e `set-sort` (RN-31 a RN-36; D-8) — CA-4, CA-12, CA-13
- [x] 8. `ops`: `drop-field` e `rename-field` (RN-20 a RN-25; D-8, D-10) — CA-5, CA-8, CA-9
- [x] 9. `ops`: `set-type`, com remoção de propriedades e conversão valor ↔ lista (RN-26 a
  RN-30; D-7) — CA-2, CA-10, CA-11
- [x] 10. `ops`: `derive`, com comparação por tipo e lista de divergências (RN-37 a RN-40; D-6)
  — CA-14, CA-15
- [x] 11. CLI `agentrec schema <op>` com `--dry-run`, `--json` e as flags do plano (RN-1, RN-3)
  - Verificação: testes de CLI das oito ops; `set-sort -- -data chave`; CA-3 pela CLI.
- [x] 12. MCP: ferramenta `schema` com `op` e parâmetros; instruções do servidor citam a
  ferramenta (RN-1) — CA-1, CA-18 (MCP)
- [x] 13. Documentação (`operacoes.md` seção Esquema, `formato.md`, README) e CHANGELOG em "Não
  lançado"
- [x] 14. Revisão contra a spec por subagente sem contexto; correções
- [x] 15. Fechamento: rastreabilidade, promoção para a doc viva, arquivamento
