# Tarefas: agentrec — MVP

Spec: [agentrec-mvp.spec.md](agentrec-mvp.spec.md) · Plano: [agentrec-mvp.plan.md](agentrec-mvp.plan.md)

## Onde parei
- Spec **fechada e arquivada** em 2026-11-28. Todas as 29 tarefas foram concluídas.
- No fechamento: P-6 resolvida (CA-20 revisado), CLI migrada para o Cobra (D-30), otimizações
  de desempenho (D-31) e doc viva criada em `docs/agentrec/` (index, formato, operacoes,
  recursos-de-agente, desenvolvimento).
- Pendente fora desta spec: confirmar o CA-19 na primeira execução do CI no GitHub; o site de
  documentação em Astro/Starlight vai numa spec futura.

## Tarefas

### Etapa A: esqueleto
- [x] 1. Criar `go.mod` (módulo `agentrec`, Go 1.27), `cmd/agentrec/main.go` com `--version`
  e `.gitignore` (binários, `.env`, `.venv`). (cobre RN-31, D-1)
  - Verificação: `go build ./...` e `go run ./cmd/agentrec --version` imprimem a versão.
- [x] 2. CI (`.github/workflows/ci.yml`): `go vet` e `go test ./...` em ubuntu, windows e
  macos; instala o GNU recutils no ubuntu e no macos. (cobre CA-19, D-13)
  - Verificação: o workflow passa o `actionlint`; a execução real fica para quando houver
    repositório remoto.
  - Resultado: `actionlint` sem erros. O CI também roda 30 s de fuzzing e o build dos snapshots.

### Etapa B: núcleo do formato (`internal/rec`)
- [x] 3. Parser sem perdas: blocos (comentário, linha em branco, descritor, registro) com
  `Raw`, `Line` e campos; continuação com `+ `/`+` e com `\` no fim da linha; LF e CRLF.
  (cobre RN-1, RN-5)
  - Verificação: testes de tabela com cada construção; os campos e valores extraídos batem
    com o esperado.
- [x] 4. Escrita: emitir `Raw` dos blocos não alterados e a forma canônica dos alterados;
  manter o final de linha detectado. (cobre RN-3, RN-4, RN-5)
  - Verificação: ler e escrever os arquivos de `testdata/` gera bytes idênticos; um bloco
    marcado como alterado sai em forma canônica (golden file).
- [x] 5. Fuzzing de ida e volta (`go test -fuzz`): parse → write → parse preserva os campos e,
  sem alterações, os bytes. (cobre RN-1, RN-3)
  - Verificação: 60 s de fuzzing sem falhas; o corpus de sementes fica em `testdata/fuzz`.
  - Resultado: 60 s e cerca de 4 milhões de execuções sem falha. As sementes vêm dos arquivos de `testdata/rec` (via `f.Add`), e não de `testdata/fuzz`.
- [x] 6. Compatibilidade com o GNU: teste que baixa exemplos da distribuição do GNU recutils
  (sem copiá-los para o repositório), faz ida e volta e roda o `recfix`; é pulado se não houver
  `recfix` nem rede. (cobre CA-1, D-13)
  - Verificação: `go test ./internal/rec -run GNU` passa localmente (o recutils já está
    instalado via Homebrew).
  - Resultado: 196 trechos extraídos da suíte de testes do GNU 1.9; os 126 aceitos pelo `recfix` passaram na ida e volta e na reescrita canônica.

### Etapa C: esquema e validação (`internal/schema`)
- [x] 7. Compilar descritores em esquema: `%rec`, `%key`, `%mandatory`, `%unique`,
  `%allowed`, `%prohibit`, `%singular`, `%size`, `%sort`, `%auto`, `%doc`, `%typedef`; marcar
  `%constraint` e `%confidential` como "not enforced"; inferir o esquema de tipos sem
  descritor. (cobre RN-6, RN-9)
  - Verificação: testes com descritores de cada tipo; o esquema compilado bate com o golden.
- [x] 8. Tipos e conversão: int, real, range, bool, date (D-10), enum, line, size, regexp
  (D-11), email, uuid, field, rec (referência). (cobre RN-6, RN-16)
  - Verificação: testes de tabela com valores válidos e inválidos por tipo; datas não ISO
    geram aviso, não erro.
- [x] 9. Validação do documento inteiro, com linha, registro, campo, regra e dica de correção;
  chaves duplicadas; referências `rec` inexistentes. (cobre RN-7, RN-8, CA-7, CA-23)
  - Verificação: arquivos de `testdata/invalid/` produzem exatamente as mensagens esperadas.
  - Resultado: as mensagens apontam a linha do **campo** (melhor que a linha do registro, prevista no plano).

### Etapa D: consulta e saída (`internal/query`, `internal/render`)
- [x] 10. Condições (eq, ne, contains, word, missing, present, gt, lt) respeitando o tipo
  declarado e campos repetidos; minigramática da CLI (`CAMPO OP VALOR`). (cobre RN-12, D-3)
  - Verificação: testes de tabela, incluindo comparação numérica (CA-9) e `has` em lista.
- [x] 11. `query`/`count` em memória: filtro, ordenação (`--sort` ou `%sort`), projeção,
  limite, total e quantidade mostrada. (cobre RN-13, RN-15, CA-24)
  - Verificação: testes sobre o dataset `memoria` do benchmark exportado para `testdata/`.
- [x] 12. Saídas recview (cabeçalho `Tipo[mostrados/total]{…}`, escapes `\\ \| \; \n`), rec e
  json; ida e volta do recview. (cobre RN-14, CA-10)
  - Verificação: golden files; um valor com `|`, `;`, `\` e quebra de linha volta idêntico.
- [x] 13. `describe`: resumo por tipo, com campos, tipos, obrigatoriedade/presença, valores
  permitidos, `%doc` e descritores não aplicados. (cobre RN-11, CA-8)
  - Verificação: golden file; para o dataset `memoria`, menos de 400 tokens (contados pelo
    script do benchmark).
  - Resultado: 168 tokens (o200k_base) para o dataset `memoria`.

### Etapa E: escritas em memória (`internal/ops`)
- [x] 14. `insert` com conversão de tipos, `%auto` (int, uuid, date), chave duplicada e
  validação. (cobre RN-16, RN-6, CA-22)
  - Verificação: testes unitários, inclusive `%auto` em `Id int` gerando máximo + 1.
- [x] 15. `update` com `set` e `append` (cria o campo se não existir; recusa os dois no mesmo
  campo) e `delete`; ambos exigem condição; resumo do efeito. (cobre RN-17, RN-18, RN-19,
  CA-11, CA-12)
  - Verificação: testes unitários com as mensagens de erro exatas.
- [x] 16. Tudo ou nada: validar o documento resultante antes de aceitar; preservar os blocos
  não tocados. (cobre RN-3, RN-7, CA-3, CA-5, CA-6)
  - Verificação: um `update` que viola o esquema num de 10 registros não altera nenhum; o diff
    de uma alteração simples só mostra as linhas do registro.
- [x] 17. Tipo obrigatório quando há mais de um no arquivo; erro listando os tipos
  disponíveis; revisão de todas as mensagens contra a RN-21. (cobre RN-20, RN-21, CA-13)
  - Verificação: testes com arquivo de dois tipos.

### Etapa F: recursos de agente (`internal/agent`)
- [x] 18. Proveniência: `Created_by`/`Created_at` no `insert` e `Updated_by`/`Updated_at` no
  `update`, RFC 3339 com fuso, nomes sobrescrevíveis por `%agentrec_*`; ator obrigatório.
  (cobre RN-22, RN-23, RN-32, CA-14)
  - Verificação: testes com relógio e ator injetados; um registro manual sem proveniência
    passa em `validate`; uma escrita sem ator é recusada.
- [x] 19. Expiração e substituição: filtragem padrão em `query`/`count`, flags de inclusão,
  validação de fuso, de referência e de ciclo. (cobre RN-24, RN-25, RN-26, CA-15, CA-16)
  - Verificação: testes unitários com relógio injetado.
- [x] 20. Compatibilidade dos recursos de agente com o GNU: o arquivo gerado nas tarefas 18 e
  19 passa no `recfix`. (cobre RN-2, CA-2)
  - Verificação: teste que roda o `recfix` (pulado se ele não estiver instalado).

### Etapa G: arquivo em disco (`internal/store`)
- [x] 21. Leitura com hash; gravação atômica (temporário + fsync + rename, permissões
  preservadas, novas tentativas no Windows). (cobre RN-28, D-6)
  - Verificação: teste que interrompe a gravação depois do temporário e confirma que o
    original está intacto.
- [x] 22. Trava `ARQ.lock` com espera configurável e verificação do hash antes do rename.
  (cobre RN-29, RN-30, D-7, D-8)
  - Verificação: CA-18 (20 processos inserindo ao mesmo tempo) e um teste que altera o arquivo
    entre a leitura e a gravação e recebe erro de conflito.
  - Resultado: 20 processos simultâneos inseriram sem nenhum conflito em 3 execuções seguidas.
- [x] 23. CRLF preservado na escrita; arquivos novos em LF. (cobre RN-5, CA-4)
  - Verificação: teste de inserção num arquivo CRLF.

### Etapa H: interfaces
- [x] 24. CLI: os 7 comandos, flags, `--actor`/`AGENTREC_ACTOR`, `--format`, códigos de
  saída 0/1/2/3, erros curtos em stderr. (cobre RN-10, RN-21)
  - Verificação: testes de ponta a ponta executando o binário sobre `testdata/`.
- [x] 25. Servidor MCP (go-sdk v1.8.0, stdio): 7 ferramentas com descrições em inglês, `file`
  quando há vários arquivos, ator padrão vindo do `clientInfo.name`, releitura a cada chamada.
  (cobre RN-10, RN-22, RN-27, CA-17, D-9)
  - Verificação: teste com o cliente em memória do SDK; um arquivo editado entre duas chamadas
    aparece na segunda.

### Etapa I: validação final
- [x] 26. Desempenho: gerar 10 mil registros e medir `query` e `update` pela CLI. (cobre CA-21)
  - Verificação: benchmark Go abaixo de 500 ms por operação.
  - Resultado (melhor de 3, pela CLI): query 91 ms, count 118 ms, update de 1 registro 234 ms, update de vários 260 ms.
- [x] 27. Benchmark Python contra o MCP: `bench/mcp_backend.py` com o pacote `mcp`; modos
  `mcp_read` e `mcp_edit` no `run_phase2`. (cobre CA-20, D-14)
  - Verificação: leitura e edição a 100% com gpt-4.1 e gpt-4.1-mini nos datasets de 50
    registros, com tokens iguais ou menores que os do protótipo (custo estimado: cerca de US$ 1).
  - Resultado: 100% de acerto em leitura e edição com gpt-4.1 e gpt-4.1-mini, sem erros de ferramenta. Tokens acima do protótipo: +12% na leitura e +21% a +24% na edição (ver P-6 na spec). Custo da rodada MCP: cerca de US$ 0,40.
- [x] 28. goreleaser para linux/darwin/windows × amd64/arm64. (cobre RN-31, D-1)
  - Verificação: `goreleaser build --snapshot` gera os 6 binários; o binário de Linux roda
    os testes de ponta a ponta.
  - Resultado: 6 binários gerados (goreleaser 2.20 numa cópia temporária com git). Os testes de ponta a ponta passaram com o binário de release (`AGENTREC_BIN=...`). O `.exe` do Windows rodou pelo WSL num caminho `C:\...`, com gravação atômica e trava funcionando.
- [x] 29. Revisão contra a spec em sessão limpa ou com um subagente; tabela de
  rastreabilidade RN/CA → teste na spec. (fechamento)
  - Verificação: todas as RN com teste ou justificativa.
  - Resultado: um subagente revisou o código em sessão independente e encontrou 13 pontos.
    Foram corrigidos, com testes:
    - validação de **todos** os valores de `Supersedes` (antes só o primeiro: ciclos e
      auto-substituição passavam);
    - `contains`/`has` em lista testa o item inteiro;
    - aviso de registros ocultos em `update`/`delete`;
    - `(untyped records)`;
    - campos novos em arquivo sem descritor;
    - substituto expirado;
    - descarte de um único espaço depois de `:`, como o GNU;
    - `--set` com `--unset` no mesmo campo;
    - `AGENTREC_LOCK_TIMEOUT`;
    - `file` ambíguo no MCP.

    Ficaram documentados no plano: a janela de conflito e o recview, que não diferencia campo
    vazio de ausente. O CA-20 ficou parcial (P-6). A tabela de rastreabilidade está na spec.
