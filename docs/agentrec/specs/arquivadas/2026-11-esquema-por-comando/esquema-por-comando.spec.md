# Evoluir o esquema por comando

> Status: **concluída** em 2026-11-29 (issue #13). Decisões do usuário em 2026-11-29: só as sete operações
> do núcleo; a proveniência não muda; `derive` com divergência é recusado; uma ferramenta MCP
> `schema` com `op`. Depois, a pedido do usuário, entrou o `init` (`agentrec schema init`, que
cria o arquivo com o esquema completo numa chamada). Na revisão (2026-11-29), o usuário decidiu
que o nome padrão do tipo vira um nome válido (RN-10, RN-33) e que o primeiro `add-field` num
arquivo sem `%field` declara também os outros campos dos registros (RN-19).

## Contexto e objetivo

Mudar o esquema hoje exige editar o cabeçalho à mão, o que contradiz "o agente só escreve por
ferramentas". No piloto, foi preciso um script próprio para trocar um campo gravado em 49
registros (`video: C007`) por um campo derivado e para acrescentar vários `doc:`.

A issue foi escrita no formato antigo (`%mandatory`, `%allowed`, `%agentrec_ref`). No `.arec`,
tudo isso é `%field` com propriedades. Um `ref` aponta para o **valor da chave** de um registro
de outro arquivo, nunca para o nome de um campo, então renomear um campo não afeta outros
arquivos.

Objetivo: criar um arquivo e evoluir o esquema sem editar o cabeçalho à mão, tanto pelo agente
quanto por uma pessoa: oito operações de esquema, na CLI e no MCP, validadas, tudo ou nada, com simulação
(`--dry-run`), alterando só o que muda.

## Regras de negócio

### Comuns

- RN-1: As operações são `init`, `add-field`, `drop-field`, `rename-field`, `set-type`, `set-doc`,
  `set-sort` e `derive`. Na CLI, `agentrec schema <op> FILE ...`; no MCP, a ferramenta `schema`
  com o parâmetro `op`. As duas interfaces chamam o mesmo código.
- RN-2: Tudo ou nada. A operação é recusada, sem gravar nada, se o resultado tiver qualquer erro
  de esquema ou de validação que o arquivo não tinha antes (como nas escritas de hoje). A
  mensagem lista os erros novos (até 10).
- RN-3: `--dry-run` (MCP: `dry_run: true`) faz todas as verificações e devolve a mesma saída da
  execução real, com a indicação de que nada foi gravado. Um erro na simulação é o mesmo erro da
  execução real.
- RN-4: Saída: uma linha de resumo (o que mudou e quantos registros foram reescritos), seguida
  do texto novo das diretivas alteradas, como será gravado. Uma diretiva removida aparece como
  removida.
- RN-5: Preservação. No cabeçalho, só as linhas da diretiva alterada mudam (com suas
  propriedades); comentários, outras diretivas, linhas em branco e a formatação feita à mão ficam
  idênticos, byte a byte. Nos registros, valem as regras de hoje: só os registros alterados são
  reescritos, na forma canônica.
- RN-6: As operações de esquema não alteram a proveniência (`@created`/`@updated`) e não exigem
  ator: mudam a estrutura, não o conteúdo.
- RN-7: Usam a mesma trava de arquivo das escritas. Um registro com erro de sintaxe que precisaria
  ser reescrito faz a operação ser recusada, como nas escritas.
- RN-8: Exceto no `init`, um campo citado na operação que não existe (nem declarado nem presente em algum registro)
  é recusado com a lista dos campos do arquivo.

### `init`

- RN-9: `schema init FILE` cria um arquivo `.arec` novo com o esquema. Se o arquivo já existe,
  é recusado (mesmo vazio), sugerindo as outras operações.
- RN-10: Opções: `--type NOME` (padrão: o nome do arquivo sem extensão, convertido em nome
  válido como no `import`: `minhas-tarefas` → `minhas_tarefas`, `2027` → `F_2027`), `--doc` (documentação
  do tipo), `--key CAMPO`, `--sort 'CAMPO -CAMPO'` e `--field` repetível, na sintaxe da linha
  `%field` (`--field 'status enum required'`).
- RN-11: Campos com propriedades (`values`, `record`, `file`, `doc`...) vêm por `--json`, um
  objeto com o esquema inteiro: `type`, `doc`, `key`, `sort` e `fields`, um array de campos
  (RN-15). No MCP, os mesmos parâmetros. `--json` e as outras opções de esquema não se misturam.
- RN-12: Se o campo de `--key` não estiver entre os campos, ele é declarado como `line`, antes
  dos outros. Sem nenhum campo e sem `--key`, o arquivo fica sem `%field` (aceita qualquer
  campo).
- RN-13: O arquivo é gravado na forma canônica: `%agentrec 1`, `%type` (com `doc`), `%key`,
  `%sort`, uma linha em branco e os `%field` na ordem dada.
- RN-14: O esquema não pode ter erro (por exemplo, `enum` sem valores, `ref` sem destino, `%sort`
  com campo desconhecido): nada é criado, e a mensagem lista os erros. A saída mostra o
  cabeçalho criado; com `--dry-run`, mostra sem criar.
- RN-15: Um campo, no `--json` do `init` e do `add-field` e no MCP, é um objeto com `name`,
  `type` (como no `%field`: `line`, `list ref`), `required`, `unique`, `doc`, `values` (array de
  `"valor"` ou `{"value": ..., "doc": ...}`), `record` e `file` (texto ou array), `broken`,
  `derive`, `role` e `auto`.

### `add-field`

- RN-16: `add-field FILE NOME --type TIPO` declara um campo. `TIPO` segue a sintaxe do `%field`
  (`line`, `list ref`...). Opções: `--required`, `--unique`, `--doc`, e as propriedades de tipo:
  `--values` (enum; cada valor `valor` ou `valor: doc`), `--record`, `--file` (ref, repetíveis),
  `--broken warn`, `--auto`, `--role`.
  O campo também pode vir inteiro por `--json`, no formato de RN-15 (no MCP, sempre assim).
- RN-17: A declaração nova entra depois do último `%field`; com `--after CAMPO`, logo depois da
  declaração desse campo.
- RN-18: Com `--default VALOR`, os registros que não têm o campo recebem o valor (convertido pelo
  tipo, como num `update`). Sem `--default`, `--required` num arquivo com registros sem o campo é
  recusado por RN-2, e a mensagem sugere `--default`.
- RN-19: Num arquivo sem nenhum `%field` (aceita qualquer campo), declarar o primeiro campo
  fecha o esquema. Por isso, os outros campos que aparecem nos registros são declarados junto,
  com o tipo deduzido dos valores, na ordem em que aparecem nos dados (o campo pedido no lugar
  dele, ou no fim). A saída lista os campos declarados assim. `--after` é recusado nesse caso.

### `drop-field`

- RN-20: `drop-field FILE NOME` remove a declaração e o campo de todos os registros. Num arquivo
  sem `%field`, remove só dos registros.
- RN-21: O campo sai também do `%sort`; se o `%sort` ficar vazio, a diretiva é removida.
- RN-22: É recusado se o campo é o `%key` ou a origem de um campo derivado. A mensagem diz o que
  fazer antes (trocar a chave à mão, ou remover o derivado).

### `rename-field`

- RN-23: `rename-field FILE DE PARA` renomeia o campo na declaração, nos registros, no `%key`, no
  `%sort` (mantendo o `-`) e na origem dos `derive:` do arquivo. Funciona também num arquivo sem
  `%field`.
- RN-24: `PARA` precisa ser um nome de campo válido e não pode existir no arquivo (declarado ou em
  algum registro).
- RN-25: Outros arquivos não são alterados, e comentários não são reescritos (um comentário que
  cita o nome antigo fica como está).

### `set-type`

- RN-26: `set-type FILE NOME TIPO` troca o tipo na linha `%field`, mantendo `required` e
  `unique`. Aceita as mesmas propriedades de tipo do `add-field` (`--values`, `--record`,
  `--file`, `--broken`, `--auto`) para o tipo novo.
- RN-27: As propriedades que não valem no tipo novo (`values` ao sair de `enum`, `record`/`file`
  ao sair de `ref`...) são removidas, e a saída lista as removidas.
- RN-28: Os valores gravados não são convertidos: cada um precisa ser válido no tipo novo, senão a
  operação é recusada por RN-2 com os registros inválidos.
- RN-29: De valor para lista (`line` → `list line`), cada valor vira uma lista de um item, gravada
  em bloco. De lista para valor, um registro com mais de um item é recusado (listando os
  registros); um item vira o valor.
- RN-30: Vale também para campo derivado; a validação usa o valor calculado.

### `set-doc`

- RN-31: `set-doc FILE ALVO=TEXTO [ALVO=TEXTO ...]` grava várias documentações numa operação. O
  `ALVO` é um campo, `campo.valor` (um valor de enum) ou `%type` (o tipo).
- RN-32: Texto vazio remove a documentação. Texto com quebra de linha é gravado em bloco `|`.
- RN-33: `%type` sem a diretiva `%type` no arquivo cria `%type <nome do arquivo>` logo depois do
  `%agentrec`, com o nome convertido como em RN-10.
- RN-34: `campo.valor` exige um campo `enum` com esse valor; num campo que não é enum, o ponto é
  recusado com a explicação.

### `set-sort`

- RN-35: `set-sort FILE CAMPO [-CAMPO ...]` substitui o `%sort` (cria se não existe). Sem campos,
  remove a diretiva.
- RN-36: Campo desconhecido é recusado (no `validate` continua aviso, porque o arquivo pode ter
  sido editado à mão).

### `derive`

- RN-37: `derive FILE NOME ORIGEM REGEX` torna o campo calculado: grava `derive: ORIGEM REGEX` na
  declaração, tira o `required` e remove o campo de todos os registros.
- RN-38: Antes, cada registro que tem o campo gravado é comparado com o valor calculado (pelo tipo
  declarado: `01` = `1` num `int`). Se algum diferir, ou se a regex não casar num registro que
  tem o campo, nada é gravado e a saída lista os registros divergentes (chave ou linha, valor
  gravado, valor calculado). Registros sem o campo gravado não são divergência.
- RN-39: Um campo não declarado num arquivo com `%field` precisa de `--type`, e a declaração é
  criada como no `add-field`. Num campo já derivado, a operação troca origem e regex, com as
  mesmas verificações.
- RN-40: É recusado se o campo é o `%key`, tem `role` ou `auto`, ou se a origem não é um campo
  declarado (as regras de hoje para derivados).

## Casos de borda e erros

- Operação desconhecida: erro com a lista das oito.
- `init` com pasta inexistente: recusado (não cria pastas). `init` de um arquivo que não termina
  em `.arec`: recusado, como nas outras operações.
- `init` com campo repetido em `--field`: recusado (erro de esquema).
- Arquivo inexistente: erro (as operações de esquema não criam arquivo).
- `add-field` de um campo já declarado: recusado, sugerindo `set-type`/`set-doc`.
- `add-field --type enum` sem `--values`, e `--type ref` sem `--record`/`--file`: recusados
  (erro de esquema, RN-2).
- `rename-field` de `DE` para o mesmo nome: recusado ("nothing to change").
- `set-doc` com o mesmo texto que já está lá: não reescreve nada e diz isso.
- `set-type` para o mesmo tipo e sem propriedades novas: "nothing to change".
- Cabeçalho com erro de esquema já existente em outra diretiva: não impede a operação (RN-2 só
  barra erros novos).
- Diretiva escrita à mão com propriedades fora da ordem: só essa diretiva é reescrita. Os
  comentários entre diretivas (na coluna 0) são mantidos; um comentário indentado dentro de uma
  diretiva já é erro de esquema hoje e continua sendo.
- `doc` multilinha já existente (`doc: |`) é lido e regravado sem perda.
- Linha `%field` com espaços extras feitos à mão: ao ser alterada, vai para a forma canônica
  (`%field nome tipo [required] [unique]`).
- CRLF e BOM preservados.

## Critérios de aceite

- CA-1 (RN-1): Cada operação funciona pela CLI e pelo MCP, com o mesmo resultado no arquivo.
- CA-2 (RN-2): Um `set-type` para `int` com um registro `abc` não grava nada e cita o registro.
- CA-3 (RN-3): Com `--dry-run`, o arquivo fica byte a byte igual e a saída é a da execução real
  com a indicação de simulação; um erro aparece igual na simulação.
- CA-4 (RN-5): Num arquivo com comentários no cabeçalho, `doc: |` multilinha em outro campo e
  registros formatados à mão, um `set-doc` muda só as linhas da diretiva alvo.
- CA-5 (RN-6): Depois de `rename-field` em 49 registros, nenhum `@updated` mudou, e a operação
  funciona sem `--actor`.
- CA-6 (RN-16, RN-17, RN-18): `add-field data --type date --required --default 2026-11-29 --after
  chave` declara o campo logo depois de `chave` e preenche os registros sem ele; sem `--default`,
  a recusa sugere `--default`.
- CA-7 (RN-19): Num arquivo sem `%field` com os campos `a` (inteiros) e `b`, `add-field b --type
  line` declara `a int` e `b line`, nessa ordem, e a saída cita `a`.
- CA-8 (RN-20, RN-21, RN-22): `drop-field status` remove a declaração, o campo dos registros e
  `status` do `%sort`; com `%sort status` sozinho, a diretiva some; `drop-field` da chave e da
  origem de um derivado são recusados.
- CA-9 (RN-23, RN-24, RN-25): `rename-field chave id` atualiza `%field`, `%key`, `%sort -chave`
  (vira `-id`), `derive: chave ...` e os registros; renomear para um campo existente é recusado;
  um `.arec` que aponta para este arquivo por `record:` fica intacto.
- CA-10 (RN-26, RN-27): `set-type status line` num `enum` remove `values` e lista a remoção;
  `set-type status enum --values a,b` num `line` com todos os valores em `a`/`b` funciona.
- CA-11 (RN-29): `set-type tags 'list line'` num campo `line` regrava cada valor como lista de um
  item; de volta para `line`, um registro com dois itens é recusado e citado.
- CA-12 (RN-31, RN-32, RN-33, RN-34): `set-doc chave=texto status.regra="confirmada"
  %type="o tipo"` grava as três numa operação; num arquivo sem `%type`, cria a diretiva; texto
  vazio remove; `chave.x` num campo `line` é recusado.
- CA-13 (RN-35, RN-36): `set-sort -- -data chave` grava `%sort -data chave`; sem campos, remove;
  campo desconhecido é recusado.
- CA-14 (RN-37, RN-38): o caso do piloto: com `video: C007` em todos os registros e chave
  `C007@24h`, `derive video chave '^([^@]+)@'` grava o `derive:`, tira o `required` e remove
  `video` de todos os registros; com um registro `video: C008` e chave `C007@24h`, nada é
  gravado e o registro é listado com os dois valores.
- CA-15 (RN-39, RN-40): `derive` de um campo não declarado sem `--type` é recusado; `derive` da
  chave é recusado.
- CA-16 (RN-8): `drop-field nada` lista os campos do arquivo.

- CA-17 (RN-9, RN-10, RN-12, RN-13): `schema init tarefas.arec --key id --field 'titulo line
  required' --sort titulo` cria `%agentrec 1`, `%type tarefas`, `%key id`, `%sort titulo` e,
  depois de uma linha em branco, `%field id line` e `%field titulo line required`; repetir o
  comando é recusado porque o arquivo existe.
- CA-18 (RN-11, RN-15): `schema init` com `--json` contendo um `enum` com valores documentados e
  um `ref` com `record:` cria o arquivo, e um `insert` logo depois funciona; pelo MCP, os mesmos
  parâmetros dão o mesmo arquivo.
- CA-19 (RN-14): `init` com `enum` sem valores não cria nada e cita o campo; com `--dry-run`, o
  arquivo não é criado e a saída mostra o cabeçalho.

## Fora do escopo

- Alterar `required`, `unique` e `%key` por comando; adicionar, remover ou renomear valores de
  enum; acrescentar ou remover destinos de `ref` isoladamente (decisão do usuário: issue nova).
- Desfazer um derivado (gravar o valor calculado nos registros).
- Renomear o tipo (`%type`) ou o arquivo, e atualizar o `record:` de outros arquivos.
- Converter valores no `set-type` (por exemplo, `1`/`0` para `true`/`false`).

## Perguntas em aberto

Nenhuma.

## Rastreabilidade

Testes em `internal/ops/schemaops_test.go`, salvo indicação.

| Regra | Critério | Teste |
|---|---|---|
| RN-1 | CA-1 | `TestSchemaCommon` (op desconhecida); `internal/cli/schema_test.go` › `TestSchemaCLI`; `internal/mcp/server_test.go` › `TestSchemaTool`, `TestTools` (lista de ferramentas) |
| RN-2 | CA-2 | `TestSetType` (valor fora do tipo); `TestSchemaKeepsOldErrors` (erro antigo não bloqueia, erro novo bloqueia) |
| RN-3 | CA-3 | `TestSchemaCommon`; `TestSchemaReviewFixes` ("nothing to change" com prefixo); `internal/store/store_test.go` › `TestDryRunAndCreateOnly` (pasta inexistente, trava); `TestSchemaCLI` (arquivo igual, mesmo erro com e sem `--dry-run`) |
| RN-4 | — | saídas conferidas em `TestSchemaCommon`, `TestAddField`, `TestSetDocAndSort`, `TestDropAndRename`, `TestSetType`, `TestDerive` |
| RN-5 | CA-4 | `TestSetDocAndSort` (só as linhas alvo mudam); `TestSchemaReviewFixes` (CRLF e BOM; `%field` à mão na forma canônica); `internal/arec/header_test.go` › `TestHeaderRoundTrip`, `TestEditDirectives`; `internal/arec/fuzz_test.go` › `FuzzRoundTrip` |
| RN-6 | CA-5 | `TestDropAndRename` (49 registros, `@updated` intacto); `TestAddField` (proveniência); `TestSchemaCLI` (sem ator) |
| RN-7 | — | `TestSchemaBrokenRecord`; a trava é a das escritas (`store.Write`, `TestDryRunAndCreateOnly`) |
| RN-8 | CA-16 | `TestSchemaCommon`; `TestAddField` (`--after` desconhecido); `TestDerive` (origem desconhecida) |
| RN-9, RN-10, RN-12, RN-13 | CA-17 | `TestSchemaInit`; `TestSchemaCLI` (`--type`, `--doc`, `--sort 'a -b'`); `TestSchemaReviewFixes` (nome do tipo convertido) |
| RN-11, RN-15 | CA-18 | `TestFieldSpecJSON`; `TestSchemaInit`; `TestSchemaTool` (`spec` sem nome, `record` em array, `default` numérico) |
| RN-14 | CA-19 | `TestSchemaInit`; `TestSchemaCLI` |
| RN-16, RN-17, RN-18 | CA-6 | `TestAddField` |
| RN-19 | CA-7 | `TestAddField` (arquivo sem `%field`) |
| RN-20, RN-21, RN-22 | CA-8 | `TestDropAndRename` |
| RN-23, RN-24, RN-25 | CA-9 | `TestDropAndRename` (outro arquivo não é aberto pela operação: ela só altera o documento recebido) |
| RN-26, RN-27 | CA-10 | `TestSetType`; `TestSchemaReviewFixes` (`role`, `record`/`file`/`broken`) |
| RN-28 | CA-2 | `TestSetType` |
| RN-29 | CA-11 | `TestSetType`; `TestSchemaReviewFixes` (valor vazio) |
| RN-30 | — | `TestSchemaReviewFixes` (`set-type` de derivado) |
| RN-31, RN-32, RN-33, RN-34 | CA-12 | `TestSetDocAndSort`; `TestSchemaReviewFixes` (doc com brancos no fim, tab, `%type` com nome convertido) |
| RN-35, RN-36 | CA-13 | `TestSetDocAndSort`; `TestSchemaCLI` (`set-sort -- -status id`) |
| RN-37, RN-38 | CA-14 | `TestDerive` |
| RN-39, RN-40 | CA-15 | `TestDerive`; `TestSchemaReviewFixes` (derivar de novo, `role`) |
