# Plano: Evoluir o esquema por comando

> Status: **concluído** em 2026-11-29. Spec: [esquema-por-comando.spec.md](esquema-por-comando.spec.md).
>
> Revisada em 2026-11-29: o caso de borda "comentários de dentro de uma diretiva são mantidos"
> passou a valer só para comentários **entre** diretivas. Um comentário indentado dentro de uma
> diretiva já é erro de esquema hoje (`unknown property "# dentro"`), então não há o que
> preservar ali (D-2).
>
> Revisada em 2026-11-29, depois da revisão por subagente:
> - D-3: a simulação também toma a trava. Sem ela, um `init --dry-run` numa pasta inexistente
>   respondia sucesso, e a execução real falhava (RN-3).
> - D-11 (nova): as operações de esquema comparam os erros antes e depois pela posição do
>   registro, e não pelo conteúdo (`schema.Issue.Pos`). A identidade usada nas escritas inclui
>   todos os campos do registro, então um erro antigo parecia novo sempre que a operação
>   reescrevia o registro ou renomeava o campo. No `rename-field`, os erros de antes são lidos
>   com o nome novo.
> - D-9: o `add-field` num arquivo sem `%field` declara os outros campos pelo tipo inferido (o
>   mesmo do `describe`), por decisão do usuário (RN-19). Antes, recusava sem saída possível.
> - D-12 (nova): o nome padrão do tipo usa `importer.FieldName`, a mesma conversão de nomes do
>   `import` (RN-10, RN-33).

## Abordagem

Tudo converge para **nós de cabeçalho** (`arec.Node`): cada operação monta ou altera nós
`%field`/`%sort`/`%type`/`%key`, e a validação continua sendo a do `schema.Compile` +
`ValidateWith`. Assim, uma regra de esquema nunca é verificada em dois lugares.

1. **`arec` aprende a editar o cabeçalho sem perda:** cada diretiva guarda o próprio texto
   original. Só a diretiva alterada é regravada na forma canônica (D-2).
2. **`store` ganha `DryRun` e `CreateOnly`:** a simulação percorre o mesmo caminho da execução
   real (trava, leitura, operação, validação) e só não grava (D-3). `CreateOnly` serve ao `init`
   (D-4).
3. **`ops` ganha `Schema(d, SchemaRequest, env)`:** um despacho por `op`, que reaproveita o
   `atomically` das escritas (cópia, operação, registros quebrados, `checkNoNewErrors`) (D-1).
4. **CLI e MCP:** o subcomando `agentrec schema <op>` e a ferramenta `schema`, finos, montando o
   `SchemaRequest`.

## Arquivos/módulos afetados

```
internal/arec/arec.go       header: Parts por diretiva (texto original + nó), leitura
internal/arec/write.go      Canonical do header por partes; writeNode com valor multilinha em bloco |;
                            API de edição: Directives, SetDirective, InsertDirective, RemoveDirective
internal/store/store.go     Options.DryRun, Options.CreateOnly
internal/schema/schema.go   PropAllowed(prop, kind) exportado (set-type, RN-27)
internal/query/query.go     Equal(sc, field, a, b) exportado (derive, RN-38)
internal/ops/schemaops.go   NOVO: SchemaRequest, FieldSpec, Schema() e as oito operações
internal/ops/schemaops_test.go  NOVO
internal/cli/schema.go      NOVO: subcomandos de agentrec schema
internal/mcp/server.go      ferramenta schema; instructions citam a ferramenta
docs/agentrec/operacoes.md  seção Esquema; formato.md e README apontam para ela; CHANGELOG
```

## Modelo de dados e contratos

### `arec`: partes do cabeçalho

```go
// Part é um trecho de um bloco de cabeçalho: uma diretiva (com suas
// propriedades) ou linhas soltas (comentários) entre diretivas.
type Part struct {
    Raw       string // texto original, com finais de linha ("" numa diretiva nova)
    Directive int    // índice em Block.Nodes; -1 para linhas soltas
    Dirty     bool   // regravar a diretiva na forma canônica
}
```

`Block.Nodes` continua existindo (é o que `Header()` e o `schema` usam), e `Block.Parts` ordena
o bloco. `Bytes()` de um bloco de cabeçalho: parte solta → `Raw`; diretiva → `Raw`, ou a forma
canônica se `Dirty` ou nova. Um cabeçalho sem nenhuma parte suja sai idêntico.

API de edição (em `Document`), com referência estável a uma diretiva:

```go
type DirRef struct{ Block *Block; Index int } // Index em Block.Nodes
func (d *Document) Directives() []DirRef                       // em ordem de arquivo
func (d *Document) Directive(r DirRef) Node
func (d *Document) SetDirective(r DirRef, n Node)               // marca Dirty
func (d *Document) InsertDirective(after *DirRef, n Node) DirRef // nil: fim do último bloco de cabeçalho
func (d *Document) RemoveDirective(r DirRef)                    // remove a diretiva e mantém as partes soltas
```

`writeNode` passa a gravar valor com `\n` como `nome: |` + linhas indentadas (hoje a quebra de
linha sairia crua, quebrando o arquivo).

### `ops`

```go
type FieldSpec struct {          // RN-15; mesmo JSON no init, no add-field e no MCP
    Name     string     `json:"name"`
    Type     string     `json:"type"`               // "line", "list ref"...
    Required bool       `json:"required,omitempty"`
    Unique   bool       `json:"unique,omitempty"`
    Doc      string     `json:"doc,omitempty"`
    Values   []EnumSpec `json:"values,omitempty"`   // "a" ou {"value":"a","doc":"..."}
    Record   StringList `json:"record,omitempty"`   // texto ou array
    File     StringList `json:"file,omitempty"`
    Broken   string     `json:"broken,omitempty"`
    Derive   string     `json:"derive,omitempty"`   // "ORIGEM REGEX"
    Role     string     `json:"role,omitempty"`
    Auto     bool       `json:"auto,omitempty"`
}
func (f FieldSpec) Node() arec.Node          // a diretiva %field com propriedades
func ParseFieldLine(s string) (FieldSpec, error) // "status enum required" (--field)

type SchemaRequest struct {
    Op      string            // init, add-field, drop-field, rename-field, set-type, set-doc, set-sort, derive
    DryRun  bool              // só muda o texto da saída; quem não grava é o store (D-3)
    Field   string            // alvo (add/drop/rename/set-type/derive)
    To      string            // rename-field
    Spec    *FieldSpec        // add-field, set-type (propriedades do tipo novo)
    After   string            // add-field
    Default any               // add-field
    Docs    []DocSet          // set-doc, na ordem dada: {Target, Text}
    Sort    []string          // set-sort, init
    Source, Regex, Type string // derive (Type quando o campo não está declarado)
    TypeName, Doc, Key string // init
    Fields  []FieldSpec       // init
}
func Schema(d *arec.Document, req SchemaRequest, env Env) (string, error)
```

### Saída (RN-4)

```
renamed video to clip: header and 49 records
%field clip line
%key clip
```

Com `--dry-run`, a primeira linha começa com `dry run (nothing written): `. Diretiva removida:
`- %sort status`. `set-type` acrescenta `removed properties: values` quando houver.

### CLI

```
agentrec schema init FILE [--type N] [--doc T] [--key F] [--sort 'F -G'] [--field 'f t ...']... | --json '{...}'
agentrec schema add-field FILE NAME --type T [--required] [--unique] [--doc T] [--values a,b:doc]
                          [--record F]... [--file P]... [--broken warn] [--auto] [--role R]
                          [--after F] [--default V] | --json '{...}'
agentrec schema drop-field FILE NAME
agentrec schema rename-field FILE FROM TO
agentrec schema set-type FILE NAME TYPE [--values ...] [--record ...] [--file ...] [--broken ...] [--auto]
agentrec schema set-doc FILE TARGET=TEXT...
agentrec schema set-sort FILE [--] [FIELD|-FIELD]...
agentrec schema derive FILE NAME SOURCE REGEX [--type T]
(todos: --dry-run)
```

`--values` na CLI é repetível ou separado por vírgula; `valor:doc` documenta o valor. O `--json`
de `init` é o objeto `{type, doc, key, sort, fields}`.

### MCP

Uma ferramenta `schema`, com `op` em `enum` e os parâmetros planos: `field`, `to`, `type`,
`spec` (FieldSpec), `after`, `default`, `docs` (objeto `alvo: texto`), `sort` (array), `source`,
`regex`, `type_name`, `doc`, `key`, `fields`, `dry_run`. A descrição lista, em uma linha por op,
quais parâmetros ela usa.

## Decisões

- D-1: as operações ficam em `internal/ops` e reaproveitam `atomically`/`checkNoNewErrors`.
  - Alternativas descartadas: pacote próprio `internal/schemaedit`.
  - Motivo: RN-2 e RN-7 são exatamente o que `atomically` já faz (cópia, registro quebrado,
    erros novos). Separar exigiria exportar esses internos.
- D-2: preservação do cabeçalho por **partes** dentro do bloco de cabeçalho, com o texto original
  de cada diretiva.
  - Alternativas descartadas: (a) regravar o bloco inteiro de forma canônica, que perde
    comentários e quebra `doc: |` hoje; (b) editar o texto por número de linha, frágil com
    várias edições na mesma operação.
  - Motivo: atende RN-5 sem mudar a leitura do `schema`. Um comentário entre diretivas vira parte
    solta e nunca é reescrito. Comentário indentado dentro de diretiva não existe no formato
    (erro de esquema), então não precisa de tratamento.
- D-3: `--dry-run` é `store.Options{DryRun: true}`: trava, lê, aplica, valida e não grava.
  - Alternativas descartadas: ler sem trava e aplicar numa cópia na CLI/MCP.
  - Motivo: RN-3 pede o mesmo erro da execução real, inclusive "arquivo existe" no `init`. Com o
    mesmo caminho, só a gravação difere.
- D-4: `init` usa `store.Write(create=true)` com `Options.CreateOnly`, que recusa um arquivo
  existente dentro da trava. O documento é montado do zero (`arec.New()` + diretivas), e a
  linha em branco antes dos `%field` é um segundo bloco de cabeçalho (RN-13).
  - Motivo: não abre corrida entre "conferir que não existe" e "criar".
- D-5: `--field`, `--json`, as flags do `add-field` e o MCP viram todos `FieldSpec` → `Node`.
  `ParseFieldLine` só divide a linha (`nome tipo [list] [required] [unique]`). Quem valida é o
  `schema.Compile` do documento resultante (RN-14, RN-2).
  - Motivo: uma regra de esquema, um lugar.
- D-6: `derive` compara gravado × calculado com `query.Equal` (a mesma igualdade do filtro `=`:
  número como número, data como data, enum em NFC), exportado do `equalTo` atual.
- D-7: `set-type` usa `schema.PropAllowed` (a tabela `propKinds` de hoje) para decidir quais
  propriedades saem (RN-27). A conversão valor ↔ lista (RN-29) é feita pela operação, registro a
  registro, antes da validação.
- D-8: `set-sort` confere os campos na própria operação, porque o `validate` só avisa (RN-36).
  `drop-field`/`rename-field` reescrevem o `%sort` mantendo o `-`.
- D-9: num arquivo sem `%field`, `add-field` confere antes os campos dos registros e recusa
  citando os que deixariam de ser aceitos (RN-19), em vez de depender da mensagem genérica do
  RN-2.
- D-10: registros alterados por `rename-field`/`drop-field`/`derive`/`set-type`/`--default` não
  ganham `@updated` (RN-6): a operação muda as entradas sem chamar o `agent` de proveniência.

## Riscos

- **Parser do cabeçalho:** `Parts` muda a leitura de todo arquivo. Mitigação: o fuzz de ida e
  volta (`fuzz_test.go`) e um teste de que todo arquivo de `testdata/` sai idêntico sem edição.
- **`rename-field` com `derive:`:** a origem é a primeira palavra da propriedade; a regex fica
  intacta, mesmo que contenha o nome antigo.
- **MCP:** uma ferramenta com muitos parâmetros opcionais pode confundir o modelo. Mitigação:
  descrição com uma linha por op e erro claro quando falta ou sobra parâmetro.

## Ordem de construção

1. `arec`: partes do cabeçalho, API de edição e `writeNode` multilinha, com testes de
   preservação.
2. `store`: `DryRun` e `CreateOnly`.
3. `ops`: `FieldSpec`, despacho, `init`, `add-field`, `set-doc`, `set-sort`.
4. `ops`: `drop-field`, `rename-field`, `set-type`, `derive`.
5. CLI `agentrec schema`.
6. MCP: ferramenta `schema`.
7. Documentação (operacoes, formato, README, instruções do MCP) e CHANGELOG.
