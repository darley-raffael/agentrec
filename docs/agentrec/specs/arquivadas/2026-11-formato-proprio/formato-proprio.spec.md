# Formato próprio (.arec)

> Status: **concluída** em 2026-11-29 (release 0.4.0). Aprovada no mesmo dia. Revisada no mesmo dia com uma revisão externa
> da sintaxe: lista sempre em bloco, opções de referência em propriedades, parser independente do
> esquema e chave composta adiada.

## Contexto e objetivo

O agentrec nasceu como superset do GNU recfile. O [inventário](anexos/inventario.md) levantou 31
problemas, quase todos impostos ou agravados pela compatibilidade:

- esquema espalhado em vários descritores;
- dois namespaces (`%type` e `%agentrec_type`);
- listas em duas formas;
- referências com duas sintaxes;
- proveniência em quatro campos por registro;
- tipos herdados que ninguém usa;
- testes e CI presos ao `recfix`.

A compatibilidade não traz benefício real: a LLM só usa as ferramentas, e ninguém usa as
ferramentas do GNU nesses arquivos.

Objetivo: um formato próprio, `.arec`. Ele mantém o que funciona no recfile (texto puro,
`campo: valor`, registro em bloco, esquema no próprio arquivo, diff limpo) e redesenha o resto.
CLI e MCP mantêm os comandos e parâmetros, exceto o tipo (`-t`), que deixa de existir.

O arquivo em disco é lido por humanos, pelo diff do git e pelo parser, nunca pela LLM. Por isso,
nas escolhas de sintaxe, uma forma única e um diff legível valem mais que economia de linhas.

Decisões tomadas com o usuário em 2026-11-29:

- extensão `.arec`;
- um tipo por arquivo;
- esquema no topo do arquivo, agrupado por campo;
- sem comando `migrate`: o `import` passa a ler `.rec`;
- multilinha em bloco indentado `|`;
- listas declaradas no tipo e sempre gravadas em bloco;
- nomes de campo continuam ASCII, e valores de `enum` aceitam Unicode;
- proveniência em linhas `@`;
- só campos declarados;
- conjunto de tipos enxuto;
- ordem descendente;
- palavras-chave em inglês;
- `#` para comentário;
- benchmark só de tokens e diff;
- chave composta e objetos aninhados fora do escopo; o `%agentrec_nested` é removido.

## Exemplo

O `aprendizados.rec` do piloto no formato novo (dois registros):

```
%agentrec 1
# Antes de pauta/roteiro/arte: agentrec query canal/dados/aprendizados.arec -w "status = testada-falhou"
%type Aprendizado
  doc: o que funciona e o que não funciona nos canais, com estado e prova (chave = slug da lição)
%key chave
%sort data

%field chave line
%field data date required
%field canal enum required
  values:
    zeca
    imensitude
    ambos
%field area enum required
  values:
    entrada
    meio
    fim
    roteiro
    visual
    camera
    som
    capa
    titulo
    interacao
    formato
    pauta
    distribuicao
%field status enum required
  values:
    hipotese: não testada ou em teste
    observada: padrão nos dados, sem teste isolado
    testada-ok: testada com 1 variável e funcionou
    testada-falhou: testada com 1 variável (ou reprovada pelo usuário) e não funcionou
    regra: confirmada várias vezes
    descartada: deixou de valer
%field evidencia enum required
  values:
    metrica
    usuario
    estudo
%field licao text required
%field testes list ref
  record: leituras.arec
  broken: warn
  doc: leituras que provam a lição
%field origem ref
  record: canais.arec
  file: ../estudos/{}.md
  broken: warn
  doc: canal de referência ou estudo
%field memoria list ref
  file: ../../memory/{}.md
  broken: warn
  doc: memória com o "como aplicar"
%field arquivo ref
  file: {}
  broken: warn
%field obs text

chave: camera-parada-rampa
data: 2026-11-24
canal: imensitude
area: camera
status: observada
evidencia: metrica
licao: Câmera parada no meio = curva em rampa (perde gente sem parar)
testes:
  - C004@44h
  - C002@48h
memoria:
  - camera-imersao
obs: C004 −28 pontos entre 20 e 45 s × C002 quase plano
@created: 2026-11-24T10:00:00-03:00 agent:canal

chave: capa-contradicao
data: 2026-11-25
canal: imensitude
area: capa
status: hipotese
evidencia: metrica
licao: |
  Capa com contradição visível segura o clique,
  mas só quando o título não repete a contradição.
@created: 2026-11-25T09:12:00-03:00 agent:canal
@updated: 2026-11-28T18:13:00-03:00 agent:revisao
```

O cabeçalho do `leituras.rec`, com campo derivado:

```
%agentrec 1
%type Leitura
  doc: números do Studio por vídeo e idade (chave VIDEO@IDADEh; EP = Zeca, C = Imensitude, G = especial)
%key chave
%sort data

%field chave line
%field video line
  derive: chave ^([^@]+)@
  doc: vídeo (parte da chave antes do @)
%field data date required
%field idade decimal required
%field ficaram decimal
  doc: % que continuaram assistindo
...
```

## Regras de negócio

### Arquivo

- RN-1: Um arquivo `.arec` é texto UTF-8, com finais de linha LF ou CRLF preservados (arquivos
  novos usam LF). A primeira linha que não é comentário é `%agentrec 1`, com a versão do formato.
  Um arquivo sem essa linha, ou com uma versão maior que a suportada, é recusado com a explicação.
- RN-2: Um arquivo guarda **um tipo** de registro. O nome do tipo vem de `%type Nome`. Sem
  `%type`, o nome é o do arquivo sem a extensão.
- RN-3: O arquivo tem duas partes, nesta ordem: o **cabeçalho** (diretivas `%` com as linhas
  indentadas logo abaixo delas) e os **registros**. Linhas em branco separam registros e podem
  aparecer no cabeçalho.
- RN-4: Uma linha que começa com `#` (sem indentação) é comentário, em qualquer posição, e é
  preservada. Não existe comentário no fim de uma linha com conteúdo: o `#` ali faz parte do valor.
- RN-5: O agentrec só lê e escreve `.arec`. Qualquer comando com um `.rec`, ou com um arquivo que
  não começa por `%agentrec`, é recusado, e a mensagem aponta o `agentrec import`.

### Sintaxe, independente do esquema

- RN-6: A leitura do arquivo não depende do esquema. O parser reconhece só as formas abaixo, e o
  esquema as interpreta depois. Assim, um arquivo com cabeçalho inválido ainda é lido, e o
  `validate` aponta todos os erros.
- RN-7: Formas de um campo, no registro e nas propriedades do cabeçalho:
  - **Valor numa linha:** `nome: valor`. Depois de `:` vem exatamente um espaço, e os espaços no
    fim fazem parte do valor. `nome:` sem nada é texto vazio, diferente de campo ausente.
  - **Texto em bloco:** `nome: |` seguido de linhas indentadas. O valor é o texto dessas linhas
    sem a indentação, unidas por `\n`, sem `\n` no fim.
  - **Lista:** `nome:` seguido de linhas indentadas que começam com `- `. Cada linha é um item, e
    o item é o texto depois de `- `.
  - **Bloco aninhado** (só no cabeçalho, em `values`): `nome:` seguido de linhas indentadas sem
    `- `. Ver RN-15.
- RN-8: A indentação é de dois espaços por nível. Tab na indentação é erro de sintaxe, com a dica.
  Uma linha indentada que não pertence a um bloco é erro de sintaxe, com a linha. Num registro,
  `nome:` vazio seguido de linhas indentadas sem `- ` também é erro.
- RN-9: Num bloco `|`, uma linha em branco pertence ao bloco só se a próxima linha não vazia
  estiver indentada no nível do bloco. Caso contrário, ela encerra o bloco. Uma linha em branco
  dentro do bloco não precisa ter espaços, porque editores costumam removê-los.
- RN-10: Um campo aparece no máximo uma vez por registro. Um campo repetido é erro.
- RN-11: As linhas `@` (RN-31) ficam sempre no fim do registro. Uma linha `@` seguida de um campo
  comum, um nome `@` desconhecido ou uma linha `@` repetida são erros.

### Cabeçalho

- RN-12: Diretivas, cada uma no máximo uma vez, exceto `%field`:
  - `%agentrec N`: versão do formato;
  - `%type Nome`: nome do tipo;
  - `%key campo`: chave;
  - `%sort campo...`: ordem padrão (RN-27);
  - `%field nome tipo [required] [unique]`: um campo por diretiva.
- RN-13: Qualquer diretiva pode ter **propriedades** em linhas indentadas logo abaixo, na sintaxe
  da RN-7. Propriedades por diretiva:
  - `%type`: `doc`;
  - `%field`: `doc`, `values`, `record`, `file`, `broken`, `derive`, `role` e `auto`.
  Propriedade desconhecida, ou que não cabe no tipo do campo (`values` num `int`), é erro de
  esquema.
- RN-14: Na linha do `%field`, depois do tipo, só valem as opções `required` (obrigatório) e
  `unique` (o valor não se repete entre registros). O resto vai em propriedades. Opção desconhecida
  é erro de esquema. A ordem das declarações é a ordem em que os campos são gravados em registros
  novos e mostrados no `describe`.
- RN-15: `values` é um bloco aninhado: uma linha por valor, no formato `valor` ou
  `valor: documentação`.
- RN-16: Nome de campo segue `[a-zA-Z][a-zA-Z0-9_]*`. Valor de `enum` aceita letras Unicode,
  dígitos, `-` e `_`, e não aceita espaço nem `:`. Valores de `enum` são normalizados para NFC
  na entrada, tanto nas escritas quanto nos filtros sobre campos `enum`.
- RN-17: Um arquivo sem nenhum `%field` aceita qualquer campo, como texto. Com pelo menos um
  `%field`, só os campos declarados são aceitos, nas escritas e no `validate`.

### Tipos

- RN-18: Tipos:
  - `text`: qualquer texto, inclusive multilinha;
  - `line`: texto sem quebra de linha;
  - `int`: inteiro decimal, com sinal opcional;
  - `decimal`: número com ponto;
  - `bool`: `true` ou `false`;
  - `date`: `AAAA-MM-DD`;
  - `datetime`: RFC 3339, com fuso obrigatório;
  - `email`;
  - `uuid`;
  - `enum`;
  - `ref`.
  Um valor fora do tipo é erro, nunca aviso. Não existem `range`, `size`, `field`, `regexp`, nem
  data em formato livre.
- RN-19: Num campo `decimal` de valor único, a entrada aceita vírgula decimal (`72,6`) e grava
  `72.6`. O arquivo sempre guarda ponto, e as saídas usam ponto. Nos filtros, a vírgula decimal é
  aceita nos operadores de um valor só (`=`, `!=`, `>`, `>=`, `<`, `<=`). Em `in`/`nin`, a
  vírgula sempre separa valores, como hoje, e a documentação orienta a usar ponto (no MCP, o
  `in` recebe um array e não há ambiguidade).
- RN-20: `enum` exige `values`.
- RN-21: `list T` declara uma lista de itens do tipo `T` (qualquer tipo, exceto `list` e `text`
  multilinha: um item tem uma linha só). A lista é **sempre gravada em bloco** (`- item`), com
  qualquer quantidade de itens. Lista vazia e campo ausente são a mesma coisa: a lista vazia não é
  gravada. No `json`, sempre array. Um campo `list` escrito à mão como valor numa linha é lido como
  lista de um item e regravado em bloco na próxima escrita do registro. Um campo que não é lista
  escrito em bloco `- ` é erro.
- RN-22: Na entrada, `-s campo=a,b` (e o mesmo valor no MCP) é dividido em itens pela vírgula,
  como hoje. Para um item com vírgula, use `--json` ou o array do MCP. Numa `list decimal`, a
  vírgula decimal não é aceita na entrada.
- RN-23: `auto` (propriedade, sem valor ou com `true`) gera o valor no `insert` quando ele não é
  informado:
  - `int`: o maior valor + 1;
  - `uuid`: um UUID v4;
  - `date` e `datetime`: o momento atual.

### Referências

- RN-24: `ref` exige pelo menos um destino, em propriedades que podem se repetir:
  - `record: arquivo.arec`: o valor é a chave de um registro nesse arquivo. Como cada arquivo tem
    um tipo, não há nome de tipo. Pode ser o próprio arquivo.
  - `file: padrão`: o valor aponta para um arquivo no disco. Em `padrão`, `{}` é substituído pelo
    valor. O valor pode ter subpastas (`analises/x.md`), mas um valor absoluto ou com o segmento
    `..` é recusado, para o padrão continuar decidindo de que pasta o arquivo vem.

  Os caminhos são relativos ao arquivo que declara, e caminho absoluto também vale. Como o resto
  da linha é o valor, caminhos com espaço funcionam. Com vários destinos, o valor é válido se casar
  com algum deles.
- RN-25: `broken: error` (padrão) ou `broken: warn` vale para o campo inteiro, com todos os
  destinos. Com `warn`, uma referência quebrada é aviso no `validate` e não bloqueia escritas. Em
  `list ref`, cada item é conferido. Um destino `record` cujo arquivo não existe, ou que não tem
  `%key`, gera aviso "not checked", como hoje.
- RN-26: `expand` funciona com destinos `record` como hoje. Destinos `file` não são expandidos: o
  valor sai como está.

### Derivados e ordem

- RN-27: `%sort` aceita um ou mais campos separados por espaço, cada um com `-` opcional para
  ordem descendente (`%sort -data chave`). O arquivo não é reordenado.
- RN-28: `derive: origem regex` torna o campo virtual: o valor é o primeiro grupo de captura (ou o
  trecho casado) da regex RE2 aplicada a `origem`. O campo nunca é gravado. Escrever nele é
  recusado, e um registro que o tenha gravado é erro no `validate`. O tipo declarado no `%field` é
  o tipo do valor derivado.

### Expiração e substituição

- RN-29: A propriedade `role` marca o campo com papel especial:
  - `role: expires`: o campo precisa ser `datetime`;
  - `role: supersedes`: o campo precisa ser `ref` ou `list ref`, com `record` apontando para o
    próprio arquivo.
  Cada papel aparece no máximo uma vez por arquivo.
- RN-30: O comportamento é o de hoje:
  - expirados e substituídos somem de `query`, `count`, `update` e `delete`, a menos que sejam
    incluídos com `include`;
  - a substituição volta a valer quando o substituto expira;
  - ciclos e auto-substituição são erros;
  - `supersedes` exige `%key`.

### Proveniência

- RN-31: A proveniência fica em linhas reservadas no fim do registro, com a data primeiro:
  ```
  @created: <datetime> <ator>
  @updated: <datetime> <ator>
  ```
  O ator é um texto sem espaços. O `insert` grava `@created`, e toda escrita que altera o registro
  grava ou substitui o `@updated`. Essas linhas não são declaradas no esquema e não podem ser
  escritas pelo agente. Registros sem elas, criados à mão, são válidos. Uma data inválida numa
  linha `@` é erro no `validate`.
- RN-32: Nas consultas, a proveniência aparece como campos virtuais: `@created` e `@updated`
  (datetime), `@created_by` e `@updated_by` (texto). Valem em `-w`, `-f`, `--sort`, `--group-by`
  e `--nearest`. Na saída, só aparecem quando projetados.
- RN-33: O ator vem de `--actor`, de `AGENTREC_ACTOR` ou do nome do cliente MCP, como hoje. Sem
  ator, a escrita é recusada. Um ator com espaço é recusado.

### Escrita e preservação

- RN-34: Uma escrita altera só os registros afetados. Registros não tocados, comentários e a
  formatação feita à mão ficam idênticos, byte a byte. Registros novos ou alterados são gravados na
  forma canônica:
  - campos na ordem das declarações;
  - campos não declarados (em arquivo sem esquema) no fim, em ordem alfabética (a entrada é um
    mapa, sem ordem);
  - proveniência por último;
  - texto multilinha (e o valor `|`) em bloco `|`; espaços nas pontas de um valor de uma linha
    são preservados na forma de uma linha (`nome:  x` vale `" x"`);
  - listas em bloco.
- RN-35: A validação antes de gravar, o tudo ou nada, a trava de arquivo e os códigos de saída
  continuam como hoje.

### Import

- RN-36: O `agentrec import` passa a ler `.rec` (pela extensão ou com `--from rec`), além de CSV,
  JSON e JSONL. Em todos os casos, grava `.arec`.
- RN-37: Na conversão de `.rec`:
  - `%type`, `%mandatory`, `%unique`/`%singular`, `%key`, `%sort`, `%doc` e `%auto` viram o
    esquema equivalente;
  - `%agentrec_list`, `%agentrec_type`, `%agentrec_ref`, `%agentrec_derive` e `%agentrec_doc`
    viram tipo e propriedades do campo;
  - campos repetidos sem declaração viram `list`;
  - `Created_by`/`Created_at` e `Updated_by`/`Updated_at` viram `@created` e `@updated`;
  - campos mapeados por `%agentrec_expires` e `%agentrec_supersedes`, ou com os nomes padrão,
    ganham o `role`;
  - `%type: campo rec Tipo` para o próprio tipo vira `ref` com `record` no próprio arquivo.
- RN-38: Um `.rec` com mais de um tipo exige `--type Nome`; sem isso, o import é recusado e a
  mensagem lista os tipos. O que não tem equivalente é listado como aviso na saída do import, sem
  bloquear:
  - `%constraint`, `%confidential`, `%size`, `%agentrec_nested`;
  - `%type ... rec` para outro tipo, que vira `line`;
  - tipos `range`, `size`, `field` e `regexp`, que viram `line`;
  - datas fora de ISO.
- RN-39: Um `%agentrec_ref` com caminho `.rec` é convertido para o mesmo caminho com `.arec`, e o
  import avisa que o outro arquivo também precisa ser importado.

### Interface

- RN-40: CLI e MCP mantêm comandos, parâmetros e saídas, exceto:
  - `-t`/`--type` e o parâmetro `type` do MCP são removidos (o `--type` do `import` fica). Passar
    `-t` dá erro explicando que cada arquivo tem um tipo só.
  - Os nomes da proveniência passam a ser `@created`, `@created_by`, `@updated` e `@updated_by`.
- RN-41: O `describe` mostra o esquema na ordem das declarações, com tipo, opções, `doc`, valores
  de `enum` com a documentação, destinos de `ref`, `broken`, derivados, chave, ordem e papéis.

## Casos de borda e erros

- Diretiva depois do primeiro registro, ou diretiva única repetida (`%key` duas vezes): erro de
  esquema, com a linha.
- `%field` repetido para o mesmo nome: erro de esquema.
- Campo `derive` com `required`, ou usado em `%key`: erro de esquema.
- `%key` com campo `list` ou derivado: erro de esquema.
- `ref` sem `record` nem `file`: erro de esquema.
- `file` com valor vazio: referência quebrada.
- `-s idade=1,5` num `decimal` simples grava `1.5`; numa `list decimal`, grava os itens `1` e `5`.
- Item de lista vazio (`- ` sem texto) é ignorado na escrita e é aviso no `validate`.
- Um item de lista com quebra de linha é recusado na escrita.
- Um texto multilinha que termina com linha vazia (ou só de espaços) é recusado na escrita: a
  linha final não sobreviveria à leitura (RN-9).
- Valor de `enum` digitado em NFD casa com o mesmo valor em NFC.
- Arquivo vazio: recusado como sem `%agentrec`. Um `insert` num arquivo que não existe cria o
  arquivo com `%agentrec 1` e sem esquema.

## Critérios de aceite

- CA-1 (RN-1, RN-5): Um arquivo sem `%agentrec 1` e um `.rec` são recusados, e a mensagem cita o
  `import`.
- CA-2 (RN-2, RN-40): `agentrec query x.arec -w ...` funciona sem `-t`, e `-t` dá erro
  explicativo.
- CA-3 (RN-3, RN-4, RN-34): Ler e gravar sem alterar nada produz o arquivo idêntico, byte a byte,
  com comentários, CRLF e formatação manual. Um `update` num registro deixa os outros idênticos.
- CA-4 (RN-6 a RN-11): Um arquivo com o cabeçalho inválido (propriedade desconhecida, tipo
  inexistente) é lido, e o `validate` lista os erros do cabeçalho e os dos registros. Tab na
  indentação, linha indentada solta e `@created` antes de um campo são erros com a linha.
- CA-5 (RN-9): Um bloco `|` com uma linha em branco interna sem espaços, seguida de linha
  indentada, faz ida e volta idêntica. Uma linha em branco seguida de um campo encerra o bloco.
- CA-6 (RN-12 a RN-17): O exemplo da spec (`aprendizados.arec`) passa no `validate`. Um campo não
  declarado é recusado na escrita.
- CA-7 (RN-18, RN-19): `-s ficaram=72,6` grava `ficaram: 72.6`, e `-w 'ficaram > 72,5'` encontra o
  registro. Uma data `27/11/2026` num `date` é erro.
- CA-8 (RN-21, RN-22): Uma `list ref` com um item é gravada em bloco `- item`, e o `json` devolve
  array. `-s testes=a,b` grava dois itens. Uma lista escrita à mão numa linha é lida como um item
  e regravada em bloco.
- CA-9 (RN-24, RN-25): Com `origem` declarado como no exemplo, um valor que é canal e um que é
  estudo passam sem aviso, e um que não é nenhum dos dois gera aviso. Um caminho com espaço em
  `file:` funciona. Um valor com `..` é recusado.
- CA-10 (RN-27): `%sort -data` devolve o mais recente primeiro.
- CA-11 (RN-28): O `video` derivado do exemplo de `leituras` funciona em `-w`, `--group-by` e
  `--nearest --per video`.
- CA-12 (RN-29, RN-30): `role: expires` e `role: supersedes` reproduzem os testes atuais de
  expiração e substituição.
- CA-13 (RN-31 a RN-33): O `insert` grava `@created`, e o `update` grava `@updated`.
  `-w '@created >= 2026-11-01'` e `--sort -@updated` funcionam. Escrever `@created` é recusado.
- CA-14 (RN-16): Com `interação` entre os valores de `area`, `-s area=interação` é aceito, e um filtro em
  NFD encontra o registro.
- CA-15 (RN-36 a RN-39): O `agentrec import` dos três `.rec` do piloto gera `.arec` que passam no
  `validate`, com os mesmos registros (mesma contagem e mesmos valores por chave), proveniência em
  `@created`/`@updated` e referências apontando para `.arec`.
- CA-16 (RN-41): O `describe` do exemplo mostra os valores de `status` com a documentação e os dois
  destinos de `origem`.
- CA-17 (benchmark): Nos datasets da fase 0 e nos arquivos do piloto, o `.arec` não aumenta as
  linhas alteradas no diff em relação ao `.rec`. Os tokens são medidos e registrados, sem meta.

## Fora do escopo

- Chave composta (`%key a + b` com `format`): vem numa spec própria. Até lá, `chave` + `derive`.
- Objetos aninhados e listas de objetos. O `%agentrec_nested` (objeto remontado na saída JSON) é
  removido: o `json` devolve os campos achatados (`Opcoes_timeout`), e o import avisa quando o
  descarta.
- Ler ou gravar `.rec` fora do `import`, e qualquer teste contra o GNU recutils.
- Comando para evoluir o esquema (issue #13): vem depois, sobre o formato novo.
- Acentos e hífen em nomes de campo.
- Comentário no fim da linha.

## Perguntas em aberto

Nenhuma. P-1 (sintaxe do cabeçalho), P-2 (palavras-chave em inglês), P-3 (`%agentrec_nested`,
removido) e P-4 (chave composta, adiada) foram respondidas em 2026-11-29.

## Rastreabilidade

| Regra | Critério | Teste |
|---|---|---|
| RN-1 | CA-1 | `arec/arec_test.go` › `TestVersion`; `store/store_test.go` › `TestNotArecRefused` |
| RN-2 | CA-2 | `ops/ops_test.go` › `TestTypeFromFileName`; `schema/schema_test.go` › `TestCompileExample` |
| RN-3, RN-4 | CA-3 | `arec/arec_test.go` › `TestExample`, `TestPreservation`, `TestHeaderThenRecordWithoutBlank`, `TestNoFinalNewline` |
| RN-5 | CA-1 | `store/store_test.go` › `TestNotArecRefused`; `cli/cli_test.go` › `TestEndToEnd` (`old.rec`) |
| RN-6 a RN-11 | CA-4 | `arec/arec_test.go` › `TestForms`, `TestSyntaxIssues`; `schema/schema_test.go` › `TestBrokenHeaderStillValidates`; `ops/ops_test.go` › `TestReviewOfTheFormat` (registro com erro não é reescrito) |
| RN-9 | CA-5 | `arec/arec_test.go` › `TestBlankLineInBlock`, `FuzzValue` |
| RN-12 a RN-17 | CA-6 | `schema/schema_test.go` › `TestCompileExample`, `TestHeaderErrors`, `TestInference`; `ops/ops_test.go` › `TestInsertAndCanonical`, `TestReviewFixes` |
| RN-18, RN-19 | CA-7 | `schema/schema_test.go` › `TestTypeChecks`; `query/query_test.go` › `TestOperators`; `ops/ops_test.go` › `TestDecimalComma`; `cli/cli_test.go` › `TestEndToEnd` |
| RN-20 | — | `schema/schema_test.go` › `TestHeaderErrors` (`enum` sem `values`) |
| RN-21, RN-22 | CA-8 | `ops/lists_test.go` › `TestListRead`, `TestListWrite`; `ops/ops_test.go` › `TestAppendCreatesList`, `TestReviewOfTheFormat`; `mcp/server_test.go` › `TestNearestMCP` |
| RN-23 | — | `ops/ops_test.go` › `TestAuto`, `TestReviewOfTheFormat` (`auto` em lista) |
| RN-24, RN-25 | CA-9 | `schema/schema_test.go` › `TestFileRefs`; `ops/refs_test.go` › `TestExternalRefsValidate`, `TestExternalRefWarn`, `TestExpandSeveralTargets`; `ops/ops_test.go` › `TestReviewOfTheFormat` |
| RN-26 | — | `ops/refs_test.go` › `TestExpand`, `TestExpandSeveralTargets`, `TestExpandSchemaPerTarget` |
| RN-27 | CA-10 | `ops/ops_test.go` › `TestQueryFormatsAndSort`; `ops/docs_test.go` › `TestSortDirectives` |
| RN-28 | CA-11 | `ops/derive_test.go` › `TestDerivedField` |
| RN-29, RN-30 | CA-12 | `agent/agent_test.go` › `TestStampAndActive`; `ops/ops_test.go` › `TestExpiresAndSupersedes`, `TestReviewFixes`; `schema/schema_test.go` › `TestSupersedes` |
| RN-31 a RN-33 | CA-13 | `agent/agent_test.go` › `TestStampAndActive`; `query/query_test.go` › `TestOperators`, `TestSort`; `ops/ops_test.go` › `TestInsertValidation`; `render/render_test.go` › `TestRecWithProvenance`; `cli/cli_test.go` › `TestEndToEnd` |
| RN-16 | CA-14 | `ops/ops_test.go` › `TestEnumNFC`; `schema/schema_test.go` › `TestTypeChecks`; `query/query_test.go` › `TestOperators` |
| RN-34, RN-35 | CA-3 | `arec/arec_test.go` › `TestPreservation`, `TestSetOrder`, `FuzzRoundTrip`; `ops/ops_test.go` › `TestUpdate`, `TestOneOfTenViolates`, `TestBOMKept` |
| RN-36 a RN-39 | CA-15 | `importer/importer_test.go` › `TestFromRecfile`, `TestFromRecfileTypes`, `TestFromRecfileReviewFixes`; `cli/cli_test.go` › `TestEndToEnd`; piloto conferido à mão (tarefa 16) |
| RN-40 | CA-2 | `cli/cli_test.go` › `TestEndToEnd` (`-t`); `mcp/server_test.go` › `TestTools` |
| RN-41 | CA-16 | `ops/docs_test.go` › `TestFieldAndValueDocs`, `TestDescribeRolesAndDerived` |
| — | CA-17 | `benchmark/bench/run_arec.py` → `benchmark/results/phase0-arec.md`. **Não atendido à risca**: alterações têm diff idêntico, mas cada registro inserido ou removido com lista tem uma linha a mais (o cabeçalho do bloco). **Aceito pelo usuário em 2026-11-29** como custo da decisão "lista sempre em bloco"; os tokens a mais só contam para quem lê o arquivo cru, e o agente recebe o `recview`, igual nos dois formatos. |
