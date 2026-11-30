# Changelog

Todas as mudanças relevantes do agentrec. O formato segue
[Keep a Changelog](https://keepachangelog.com/pt-BR/1.1.0/) e as versões seguem
[SemVer](https://semver.org/lang/pt-BR/).

## [Não lançado]

## [0.6.0] - 2026-11-30

### Mudado

- `~` (`contains`) e `has` deixaram de ser o mesmo operador (#21). `~` procura um trecho também
  nos itens de uma lista (`Tags ~ fís` casa com `física`; antes exigia o item inteiro), e `has`
  compara o valor inteiro também em texto (`Titulo has céu` não casa mais com "Por que o céu é
  azul"). Ambos sem diferenciar maiúsculas. Quem usava `Tags ~ x` esperando o item inteiro deve
  trocar por `has`, e quem usava `has` para procurar trecho em texto, por `~`. No MCP, o operador
  `has` passa a existir ao lado de `contains`.

## [0.5.0] - 2026-11-29

### Adicionado

- `agentrec schema`, para criar um arquivo e mudar o esquema sem editar o cabeçalho à mão (#13):
  `init` (cria o arquivo com tipo, chave, ordem e campos; campos completos por `--json`),
  `add-field` (com `--after` e `--default`), `drop-field`, `rename-field` (declaração, `%key`,
  `%sort`, `derive:` e registros), `set-type` (inclusive valor ↔ lista), `set-doc` (campos,
  valores de enum e o tipo, vários numa chamada), `set-sort` e `derive` (torna um campo gravado
  em calculado, recusando se algum valor gravado diferir do calculado). Tudo ou nada, com
  `--dry-run`; só as diretivas alteradas são reescritas e a proveniência não muda. No MCP, a
  ferramenta `schema`, com `op`.

### Corrigido

- Um cabeçalho regravado pelo agentrec perdia os comentários entre diretivas e quebrava um `doc`
  de várias linhas; agora cada diretiva é regravada sozinha e o `doc` multilinha vai em bloco `|`.

## [0.4.1] - 2026-11-29

### Adicionado

- Destino `file:` com `*` no padrão, para nomes com uma parte que o valor não carrega, como a
  data de um estudo: `file: ../estudos/*-{}.md` faz `primeiros-3s` encontrar
  `2026-11-26-primeiros-3s.md`. O `*` não atravessa pastas; vários arquivos casando é aviso de
  ambiguidade (#20).

### Corrigido

- `agentrec import` de um recfile descartava os comentários do topo do arquivo e os de dentro
  do descritor; agora eles vão para o cabeçalho do `.arec`.

## [0.4.0] - 2026-11-29

Formato próprio: o agentrec deixa de ser superset do GNU recfile. **Mudança incompatível:**
arquivos `.rec` precisam ser convertidos uma vez com `agentrec import ARQ.rec -o ARQ.arec`.

### Mudado

- Arquivos `.arec` no lugar de `.rec`: a primeira linha é `%agentrec 1`, cada arquivo tem um tipo
  de registro e o esquema fica no topo, agrupado por campo (`%field nome tipo [required]
  [unique]`, com propriedades indentadas como `doc`, `values`, `record`, `file`, `broken`,
  `derive`, `role` e `auto`). Os descritores `%rec`, `%type:`, `%mandatory`, `%allowed` e
  `%agentrec_*` não existem mais.
- Listas são declaradas no tipo (`list T`) e gravadas sempre em bloco (`  - item`); texto
  multilinha usa bloco `|`.
- Proveniência em linhas `@created`/`@updated` no fim do registro, no lugar dos quatro campos
  `Created_by`...; nas consultas, `@created`, `@created_by`, `@updated` e `@updated_by`.
- Só campos declarados são aceitos (um arquivo sem `%field` aceita qualquer campo).
- Tipos: `text`, `line`, `int`, `decimal`, `bool`, `date`, `datetime`, `email`, `uuid`, `enum` e
  `ref`. Saem `real` (agora `decimal`), `range`, `size`, `field`, `regexp`, inteiro hexadecimal,
  booleanos `yes`/`no` e datas fora de ISO; um valor fora do tipo é sempre erro.
- `-t`/`--type` sai da CLI e o parâmetro `type` sai do MCP: cada arquivo tem um tipo.
- `%agentrec_nested` foi removido: o JSON devolve os campos achatados (`Pai_filho`).
- O CI não instala mais o GNU recutils.

### Adicionado

- `agentrec import` lê recfile (`.rec` do agentrec 0.3 ou do GNU) e converte esquema,
  proveniência e listas, avisando o que não tem equivalente. CSV e JSON também gravam `.arec`.
- Referências com vários destinos e para arquivos no disco: `record: x.arec` e `file:
  pasta/{}.md`, com `broken: warn` para o campo todo (#14, #15).
- Vírgula decimal na entrada de campos `decimal` e nas condições de um valor só (#16).
- `%sort -campo` (descendente) e vários campos no `%sort`.
- Valores de `enum` com letras de qualquer alfabeto, normalizados para NFC.
- Erros de sintaxe não impedem a leitura: o `validate` lista todos, com a linha.


## [0.3.2] - 2026-11-28

### Adicionado

- `validate --strict` e `validate --max-warnings N`: saem com 1 quando há avisos (todos, ou mais
  de N), para pre-commit e CI barrarem referências `warn` quebradas novas (#18).
- MCP: o `describe` informa a versão do servidor, e quando o executável no disco é trocado com o
  servidor aberto, as respostas avisam que é preciso reiniciar o cliente MCP (#17).

### Mudado

- A documentação não pede mais para fechar os clientes MCP antes do `agentrec upgrade` no Windows:
  a troca funciona com eles abertos. O `upgrade` lembra de reiniciá-los (#17).

### Corrigido

- No Windows, um segundo `agentrec upgrade` falhava enquanto um servidor MCP iniciado antes do
  primeiro ainda rodava a partir do `agentrec.exe.old`; agora o executável em uso vai para um
  nome livre (`agentrec.exe.<n>.old`), removido num upgrade seguinte.

## [0.3.1] - 2026-11-28

### Corrigido

- `%sort` com valor que não é nome de campo (como `-data`) passava no `validate` e fazia todo
  `query` falhar; agora é erro de esquema com a explicação, e o `query` o ignora. Campo de `%sort`
  inexistente é aviso. A dica de ordenação do `describe` deixa claro que `--sort -campo` é
  parâmetro da consulta (#12).
- O `validate` avisa vírgulas em listas de campos (`%sort: a,b`, `%mandatory: a, b`) e um segundo
  `%sort`, que o GNU recutils recusa.

## [0.3.0] - 2026-11-28

### Adicionado

- Scripts de instalação e atualização: `curl -fsSL .../install.sh | sh` (Linux e macOS) e
  `irm .../install.ps1 | iex` (Windows), com checksum conferido.
- `query --nearest Campo=valor [--per A,B]` (MCP: `nearest`, `per`): o registro mais próximo de
  um valor (número ou data), por grupo.
- `update`/`delete --expect N` (MCP: `expect`): trava otimista; outra quantidade não grava nada
  e sai com 2.
- `%agentrec_doc`: documentação de campos e de valores de `enum`, mostrada no `describe`.
- `describe` sugere ordenação quando o tipo tem campo de data e não tem `%sort`.
- `%agentrec_ref ... warn`: referências quebradas como aviso, sem bloquear escritas.
- `%agentrec_derive: Campo Origem regex`: campo virtual calculado da origem, usável em filtros,
  projeção, ordenação, agrupamento e `--nearest`; nunca é gravado.
- `--format table` (com `--width`) e `--format md` no `query` e no `aggregate`.
- `agentrec import`: cria um recfile de CSV, JSON ou JSONL, deduzindo tipos, `enum`,
  `%mandatory`, listas e objetos.
- `agentrec upgrade` (`--check`, `--version`, `--force`): atualiza o próprio executável a partir
  das releases do GitHub, conferindo o checksum.

### Alterado

- Numa lista gravada numa linha, um valor com o separador vira vários itens
  (`-s Testes=C1,C2`), em vez de ser recusado.
- No `recview`, o `;` só é escapado em colunas de lista; em texto comum sai como está.
- O arquivo de trava passou a ser oculto: `.memoria.rec.lock` em vez de `memoria.rec.lock` (no
  Windows, também com o atributo de oculto). Os `memoria.rec.lock` antigos podem ser apagados
  depois de atualizar; enquanto houver um agentrec 0.2.0 ou anterior gravando no mesmo arquivo,
  ele e a versão nova não se enxergam na trava.

## [0.2.0] - 2026-11-28

### Adicionado

- Operação `aggregate` (CLI e MCP): `count`, `sum`, `avg`, `min` e `max` sobre os registros
  filtrados, com `group_by`, `sort` por coluna do resultado e `limit`.
- Descritor `%agentrec_ref: Campo arquivo.rec [Tipo]`: referência à chave de um tipo em outro
  arquivo, conferida pelo `validate` e pelas escritas.
- `query --expand` (MCP: `expand`): traz os registros referenciados por campos `rec` ou
  `%agentrec_ref`.
- Descritor `%agentrec_list`: declara listas (JSON sempre array) e, com separador, grava a lista
  numa linha só (`Tags: a, b`), com lista vazia distinta de campo ausente; o tipo dos itens
  dessa lista vai em `%agentrec_type`.
- Descritor `%agentrec_nested`: reconstrói objetos (`Opcoes_x` → `"Opcoes": {"x": ...}`) na
  saída JSON.

### Corrigido

- Chave de tipo numérico comparada pelo valor: `01` e `1` passam a ser a mesma chave na
  validação, no `upsert` e nas referências.

## [0.1.0] - 2026-11-28

Primeira versão.

### Adicionado

- Leitura e escrita de recfiles compatíveis com o GNU recutils, preservando byte a byte o que não
  mudou; esquema e validação pelos descritores do próprio arquivo (`%key`, `%type`, `%mandatory`,
  `%allowed`, `%auto`, `%sort` e outros).
- Operações `describe`, `query`, `count`, `insert`, `update`, `upsert`, `delete` e `validate`, com
  o mesmo comportamento na CLI e no servidor MCP (`agentrec mcp`).
- Filtros `=`, `!=`, `in`, `nin`, `~`/`has`, `word`, `>`, `>=`, `<`, `<=`, `missing` e
  `present`, comparando pelo tipo declarado.
- Saída compacta `recview`, além de `rec` e `json`.
- Recursos para agentes: proveniência automática, expiração e substituição de registros.
- Trava de arquivo e gravação atômica; códigos de saída para erro de uso, conflito e erro interno.
- Binários para linux, macOS e windows (amd64 e arm64).

[Não lançado]: https://github.com/darley-raffael/agentrec/compare/v0.6.0...HEAD
[0.6.0]: https://github.com/darley-raffael/agentrec/compare/v0.5.0...v0.6.0
[0.5.0]: https://github.com/darley-raffael/agentrec/compare/v0.4.1...v0.5.0
[0.4.1]: https://github.com/darley-raffael/agentrec/compare/v0.4.0...v0.4.1
[0.4.0]: https://github.com/darley-raffael/agentrec/compare/v0.3.2...v0.4.0
[0.3.2]: https://github.com/darley-raffael/agentrec/compare/v0.3.1...v0.3.2
[0.3.1]: https://github.com/darley-raffael/agentrec/compare/v0.3.0...v0.3.1
[0.3.0]: https://github.com/darley-raffael/agentrec/compare/v0.2.0...v0.3.0
[0.2.0]: https://github.com/darley-raffael/agentrec/compare/v0.1.0...v0.2.0
[0.1.0]: https://github.com/darley-raffael/agentrec/releases/tag/v0.1.0
