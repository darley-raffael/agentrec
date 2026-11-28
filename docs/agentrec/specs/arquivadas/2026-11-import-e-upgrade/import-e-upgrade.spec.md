# Importar CSV/JSON/JSONL e atualizar a própria ferramenta

> Status: **aprovada** em 2026-11-28 (issue #6 e pedido do usuário; decisões delegadas ao agente).

## Contexto e objetivo

- #6: para migrar um banco existente, foi preciso escrever um conversor próprio.
- O usuário pediu um comando para o agentrec se atualizar, sem depender de lembrar o comando de
  instalação.

## Regras de negócio

### `agentrec import`

- RN-1: `agentrec import ORIGEM -t Tipo [--key Campo] [-o saida.rec] [--schema-only]` lê CSV (com
  cabeçalho), JSON (array de objetos) ou JSONL (um objeto por linha), pelo sufixo do arquivo ou por
  `--from csv|json|jsonl`, e escreve um recfile com o esquema deduzido e os registros. Sem `-o`, a
  saída vai para a saída padrão. `-o` não sobrescreve um arquivo que já existe.
- RN-2: Os nomes de campo são convertidos para nomes válidos de recfile: acentos comuns viram a
  letra sem acento, outros caracteres inválidos viram `_` e um nome que começa com número ganha
  `F_` na frente. Dois nomes de origem que resultam no mesmo nome é erro, listando os dois.
- RN-3: Valor vazio ou `null` é campo ausente. No JSON, array de valores simples vira lista
  (campo repetido, com `%agentrec_list`), e objeto vira campos `Pai_filho` (com
  `%agentrec_nested`). Array de arrays ou de objetos é recusado com o caminho do valor.
- RN-4: Tipos deduzidos por campo, sobre todos os valores, só na forma que o GNU recutils aceita:
  todos inteiros (`-12`, `0x1F`; não `+5`) → `int`; números decimais (`-1.5`, `.5`; não `1.` nem
  `1e5`) → `real`; `true`/`false` → `bool`; datas ISO 8601 → `date`; até 8 valores distintos, com
  ao menos uma repetição, numa linha só, começando com letra ou número e formados por letras sem
  acento, números, `_` e `-` → `enum`; nos demais casos, sem `%type`.
- RN-5: Campos presentes em todos os registros entram em `%mandatory`. Com `--key`, o campo tem de
  existir em todos os registros e ser único; vira `%key`. Sem `--key`, não há chave.
- RN-6: A saída começa com um comentário dizendo de onde veio e pedindo revisão do esquema, e é
  conferida pelo próprio `validate` antes de ser escrita. `--schema-only` escreve só o cabeçalho
  e o descritor.

### `agentrec upgrade`

- RN-7: `agentrec upgrade` consulta a última release no GitHub; se ela for mais nova que a
  versão em uso, baixa o arquivo do sistema e da arquitetura atuais, confere o SHA-256 com o
  `checksums.txt` da release e substitui o executável em uso. `--version X` instala uma versão
  específica (inclusive mais antiga).
- RN-8: `--check` só informa se há versão nova, sem baixar nada.
- RN-9: Já na versão mais recente, responde que está atualizado e não baixa nada. Um build de
  desenvolvimento (`dev`) só é substituído com `--force`.
- RN-10: No Windows, o executável em uso é renomeado para `agentrec.exe.old` e o novo é posto no
  lugar; o `.old` é apagado na próxima atualização. Sem permissão de escrita na pasta do
  executável, a mensagem diz isso e sugere o script de instalação.

## Casos de borda e erros

- CSV com linhas de tamanho diferente do cabeçalho: erro com o número da linha.
- CSV com BOM UTF-8: o BOM é ignorado. CSV com `;` no cabeçalho e sem `,`: `;` é o separador.
- Cabeçalho CSV com nome repetido, ou dois nomes de origem que viram o mesmo campo (inclusive
  `a.b` de um objeto e `a_b`): erro citando os dois.
- Valor só de espaços: vazio (campo ausente).
- Chave numérica com valores equivalentes (`01` e `1`): erro de chave repetida.
- Conteúdo depois do array JSON: erro. Erros de JSON citam a linha onde o registro termina.
- CSV só com cabeçalho: recfile só com o descritor (os nomes das colunas não são guardados).
- JSON que não é array de objetos, ou JSONL com linha inválida: erro com a linha.
- Arquivo de origem vazio: recfile só com o descritor.
- `--key` com valor repetido ou ausente: erro citando o registro.
- `upgrade` sem rede ou com release sem arquivo para o sistema: erro claro, executável intacto.
- Checksum diferente, ou binário vazio no arquivo da release: erro, executável intacto.
- `--check --version X`: diz se X é mais nova, mais antiga ou a versão em uso.

## Critérios de aceite

- CA-1 (RN-1, RN-4, RN-5): um CSV com `id,data,views,canal,obs` gera `%key: id`, `%type: data
  date`, `%type: views int`, `%type: canal enum ...` e `%mandatory` com os campos sempre
  presentes; o resultado passa no `validate` e no `recfix`.
- CA-2 (RN-2): colunas `Título` e `1ª visita` viram `Titulo` e `F_1_visita`.
- CA-3 (RN-3): um JSON com `tags: ["a","b"]` e `opcoes: {"t": 1}` gera duas linhas `tags`,
  `%agentrec_list: tags`, `opcoes_t` e `%agentrec_nested: opcoes`.
- CA-4 (RN-5): `--key id` com `id` repetido é erro.
- CA-5 (RN-6): `--schema-only` mostra só o descritor; `-o` existente é recusado.
- CA-6 (RN-7, RN-8, RN-9): com um servidor de releases de teste, `upgrade --check` informa a
  versão nova, `upgrade` substitui o executável e uma segunda execução diz que está atualizado.
- CA-7 (RN-7): checksum errado deixa o executável intacto.

## Fora do escopo

- Importar para um arquivo existente (acrescentar registros): use `insert --json` em lote.
- Excel e outros formatos.
- Atualização automática ou aviso de versão nova em outros comandos.

## Perguntas em aberto

Nenhuma.

## Rastreabilidade

| Regra | Critério | Teste |
|---|---|---|
| RN-1, RN-4, RN-5 | CA-1 | `internal/importer/importer_test.go` › `TestCSV` (tipos, enum, `%mandatory`, `recfix`), `TestReviewFixes` (formas do GNU, `;`, vazio de espaços) |
| RN-2 | CA-2 | `TestCSV` (`Título`, `1ª visita`); `TestFieldName`; `TestErrors` e `TestReviewFixes` (colisões, cabeçalho repetido, `a.b` contra `a_b`) |
| RN-3 | CA-3 | `TestJSON` (lista, objeto aninhado, quebra de linha, JSONL); `TestErrors` (lista de listas) |
| RN-5 | CA-4 | `TestErrors` (chave repetida, ausente); `TestReviewFixes` (`01` e `1`, chave com barra final) |
| RN-6 | CA-5 | `TestErrors` (vazio, `--schema-only`); `internal/cli/cli_test.go` › `TestEndToEnd` (`-o`, não sobrescreve, `validate` do resultado) |
| RN-7, RN-8, RN-9 | CA-6 | `internal/upgrade/upgrade_test.go` › `TestUpgrade` (`--check`, troca, atualizado, comparação numérica, versão explícita), `TestUpgradeReviewFixes` (`--check --version`) |
| RN-7 | CA-7 | `TestUpgradeRefusals` (checksum, `.new` não sobra, build dev, release ausente, versão inválida); `TestUpgradeReviewFixes` (binário vazio) |
| RN-10 | — | `TestUpgradeReviewFixes` (caminho do Windows simulado: `.old` criado e apagado na execução seguinte); a mensagem de permissão é conferida por leitura do código |
