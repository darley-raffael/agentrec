# Plano: Formato próprio (.arec)

> Status: **concluído** em 2026-11-29. Spec:
> [formato-proprio.spec.md](formato-proprio.spec.md).

## Abordagem

A mudança troca a base do sistema: o formato do arquivo e o esquema. Por isso não há como manter
os dois formatos funcionando juntos sem duplicar `ops`, `query` e `render`. O caminho é:

1. **Construir ao lado:** um pacote novo `internal/arec`, com parser e escritor sem perdas,
   testado sozinho. Nada do resto muda ainda.
2. **Guardar o legado:** o parser de recfile atual e a leitura dos descritores vão para
   `internal/legacy`, só para leitura, usados apenas pelo `import`.
3. **Trocar a base de uma vez:** `schema` passa a compilar o cabeçalho `.arec`. `agent`, `ops`,
   `query`, `render`, `store`, `cli` e `mcp` passam a usar `arec`. Os testes são portados no
   mesmo passo. É a etapa grande: o código só volta a compilar no fim dela.
4. **Completar:** `import` de `.rec`, CI sem GNU, benchmark, conversão do piloto e documentação.

Para a etapa 3 ser mecânica, o `arec` imita a API que `ops` já usa do `rec` (`Document`,
`Block`, `Get`, `GetAll`, `Set`, `Append`, `Fields`, `FieldLine`, `NewRecord`, `Clone`,
`InsertAfter`, `Remove`). As chamadas a essa API estão concentradas em poucos lugares:
`ops.go:446-786`, `agent.go`, `render.go`, `schema.Values/Present` e `refs.go`. Quem muda de
verdade é o `schema`, que passa a ter o modelo por campo (`FieldDef`), e não mais mapas por
descritor.

O trabalho fica numa branch `formato-proprio`, e a release será a **0.4.0**, com mudança
incompatível.

## Arquivos/módulos afetados

```
internal/arec/            NOVO: parser e escritor .arec (sintaxe da spec, RN-1 a RN-11)
internal/legacy/          NOVO: cópia só de leitura do parser recfile e da leitura de descritores (import)
internal/rec/             REMOVIDO no fim da etapa 3 (inclusive gnu_test e o corpus do GNU)
internal/schema/          reescrito: FieldDef, tipos novos, compile do cabeçalho, validate
internal/agent/           proveniência @created/@updated; expires/supersedes por role
internal/ops/             porta para arec/FieldDef; -t removido; vírgula decimal; NFC; %allowed some
internal/query/           vírgula decimal nos operadores de um valor; campos @ virtuais
internal/render/          listas sempre como lista; nested removido
internal/store/           só .arec; mensagem apontando o import
internal/cli/, internal/mcp/   -t/type removidos (-t dá erro); textos de ajuda
internal/importer/        lê .rec via legacy; grava .arec em todos os formatos
.github/workflows/ci.yml  sem instalação do recutils
testdata/                 fixtures .arec; .rec só como entrada do import
benchmark/bench/formats.py   formato arec (CA-17)
docs/agentrec/*.md, README.md, CHANGELOG.md
```

## Modelo de dados e contratos

### `internal/arec`

```go
type Field struct {
    Name  string
    Value string   // valor de linha ou bloco | (texto)
    Items []string // lista (- item); nil quando não é lista
    List  bool     // a forma no arquivo é lista
}

type Entry struct {           // uma linha lógica de um registro
    IsComment bool
    Comment   string
    Field     Field
    Line      int
}

type Meta struct {            // @created / @updated
    Name string               // "created" | "updated"
    At   string               // texto original da data
    By   string
    Line int
}

type Block struct {           // registro, comentário ou linhas em branco
    Kind    Kind
    Raw     string
    Line    int
    Entries []Entry
    Meta    []Meta
    Dirty   bool
}

type Node struct {            // diretiva ou propriedade do cabeçalho
    Name     string           // "%field", "doc", "values", "hipotese"...
    Value    string
    Children []Node           // propriedades; em values, um nó por valor
    Line     int
}

type Document struct {
    Version int
    Header  []Node            // diretivas, na ordem do arquivo
    HeaderRaw string         // bytes originais do cabeçalho (preservação)
    HeaderDirty bool
    Blocks  []*Block          // depois do cabeçalho
    LE      string
    Issues  []SyntaxError     // erros que não impedem a leitura (RN-6)
}
```

- `Parse` só recusa o que torna o arquivo ilegível: a falta de `%agentrec`, uma versão maior que
  a suportada, ou uma linha fora de qualquer forma conhecida. Os outros erros de sintaxe vão para
  `Issues` e aparecem no `validate`.
- `Set(name, values, list bool)` e `Append`. O `list` vem do esquema, chamado por `ops`. O bloco
  não conhece o esquema.
- A posição de um campo novo no registro segue a ordem das declarações, passada por `ops` como
  `order []string`. Isso substitui o `tail map[string]bool` de hoje.

### `internal/schema`

```go
type FieldDef struct {
    Name     string
    Type     *Type            // kind: text line int decimal bool date datetime email uuid enum ref
    List     bool
    Required, Unique bool
    Doc      string
    Values   []EnumValue      // {Value, Doc}
    Targets  []Target         // {Kind: "record"|"file", Path}
    Warn     bool             // broken: warn
    Derive   *Derive
    Role     string           // "", "expires", "supersedes"
    Auto     bool
    Line     int
}

type Schema struct {
    Name, Doc string
    Key       string
    Sort      []SortKey       // {Field, Desc}
    Fields    []*FieldDef     // na ordem das declarações
    byName    map[string]*FieldDef
    Open      bool            // sem %field: aceita qualquer campo (RN-17)
    Expires, Supersedes string // campos com role
    Records   int
    Issues    []Issue
    Inferred  []*FieldInfo    // inferência para arquivos abertos e para o describe
}
```

Os métodos usados por `ops`, `query` e `render` continuam com o mesmo nome e significado:
`Values`, `Present`, `IsList`, `Kind`, `KeyNorm`, `Known`, `FieldNames` e `Field`. Somem
`Lists`, `Refs`, `Nested`, `FieldDocs`, `ValueDocs`, `Agent`, `Allowed`, `Prohibit`, `Size`,
`NotEnforced` e os tipos herdados.

### Campos virtuais

`Values(r, "@created")` devolve a data da `Meta`; `@created_by` devolve o ator, e o mesmo vale
para `@updated`. `Kind("@created")` é `datetime`. Com isso, filtros, ordenação, agrupamento e
`nearest` funcionam sem código novo (RN-32).

## Decisões

- D-1: Pacote novo `internal/arec`, e não evolução do `internal/rec`.
  - Alternativas descartadas: adaptar o parser atual com flags de formato.
  - Motivo: o `rec` carrega toda a gramática do GNU (continuação `+`/`\`, espaço depois de `:`,
    descritores remotos). Começar limpo é menor do que remover isso aos poucos, e o pacote novo
    pode ser testado sozinho antes da troca.

- D-2: O legado (`rec` e a leitura de descritores do `schema` atual) é copiado para
  `internal/legacy` antes da reescrita e usado só pelo `import`.
  - Alternativas descartadas: o import interpreta os descritores do zero; ou o import fica
    para depois da remoção, recuperando o código do git.
  - Motivo: o código de leitura de `%type`, `%agentrec_list`, `%agentrec_ref` e outros já está
    testado. Copiar e enxugar (sem escrita nem validação) evita reescrever regras sutis, como os
    tipos do GNU e as listas numa linha.

- D-3: O cabeçalho é lido como uma árvore genérica de nós (`Node`), que o `schema` interpreta.
  - Alternativas descartadas: o parser já entende `%field` e as propriedades.
  - Motivo: RN-6, porque uma propriedade desconhecida não pode impedir a leitura. Também deixa a
    sintaxe pronta para o comando de esquema (#13), que vai editar nós.

- D-4: Preservação do cabeçalho. O cabeçalho é um bloco só: sem alteração, é regravado byte a
  byte. Alterado (por exemplo, pelo futuro #13), é regravado inteiro na forma canônica. Nesta
  spec, nenhuma operação altera o cabeçalho, porque o `%allowed` automático de hoje some com a
  RN-17.
  - Motivo: atende a RN-34 sem preservar formatação por nó, que nada nesta spec usa.

- D-5: Ordem dos campos num registro alterado: um campo novo entra na posição da sua declaração,
  depois do último campo declarado antes dele que já existe no registro. Os campos que já estavam
  no registro não se movem.
  - Alternativas descartadas: reordenar o registro inteiro a cada escrita.
  - Motivo: diff mínimo (RN-34), e um registro feito à mão, com outra ordem, não é reescrito.

- D-6: A vírgula decimal (RN-19) é tratada em dois lugares:
  - nas escritas, em `ops`, ao normalizar valores de campos `decimal` que não são lista;
  - nos filtros, em `query`, ao comparar um campo `decimal` com os operadores de um valor.
  O `in`/`nin` não muda.

- D-7: Normalização NFC dos valores de `enum` com `golang.org/x/text/unicode/norm`.
  - Alternativas descartadas: não normalizar (o CA-14 falharia); ou normalizar todo valor de
    texto (mudaria dados de usuário sem necessidade).
  - Motivo: é o pacote de fato para isso em Go, mantido pelo time do Go. A dependência nova é
    pequena e não usa cgo.

- D-8: `-t`/`--type` continua registrado na CLI, oculto, só para dar o erro explicativo da
  RN-40. No MCP, o parâmetro `type` some do esquema das ferramentas.
  - Motivo: um script antigo com `-t` recebe uma explicação, e não um "unknown flag".

- D-9: Datas. `date` aceita só `AAAA-MM-DD`; `datetime` aceita só RFC 3339 com fuso. O
  `ParseDate` atual, que aceita vários layouts e trata data sem fuso como aviso, vira duas funções
  estritas.

- D-10: Os testes são portados na etapa de troca, e não depois. As fixtures `.rec` embutidas nos
  testes (~3.800 linhas de teste) são convertidas para `.arec`. Os testes GNU (`gnu_test.go`, os
  `*GNU` de `ops` e `refs`) e a instalação do recutils no CI são removidos. Os testes de fuzz de
  ida e volta passam para o `arec`.
  - Motivo: sem os testes, a troca não tem verificação; e testes que mudam de forma junto com o
    código são mais fáceis de revisar que uma segunda onda.

- D-11: Conversão do piloto. O CA-15 roda o `import` sobre **cópias** dos três arquivos do piloto,
  na pasta de rascunho, e compara contagem e valores. O projeto piloto não é alterado: a migração
  real fica com o usuário, com o comando documentado.

- D-12: O benchmark (CA-17) ganha o formato `arec` em `formats.py` e roda só a fase 0 (tokens e
  diff). O resultado vai para `benchmark/results/phase0-arec.md`.

- D-14: Correções da revisão contra a spec (tarefa 18).
  - Um registro com erro de sintaxe (linhas que o parser pulou) não é reescrito: a escrita é
    recusada com a linha, para não perder o que não foi lido (`Block.Broken`).
  - Listas declaradas são normalizadas quando o registro é escrito: forma de uma linha vira
    bloco e itens vazios somem (RN-21).
  - Um valor que não pode ser caminho num destino `file:` é erro mesmo com `broken: warn`; um
    destino `record:` não conferido torna o valor "not checked", nunca erro (RN-24, RN-25).
  - Derivado fora do tipo é erro (RN-18); `--format rec` só mostra a proveniência projetada
    (RN-32); o nome do cliente MCP vira ator sem espaços (RN-33); BOM UTF-8 é aceito e mantido.
  - Import: `%doc` de várias linhas vira uma linha, `%sort` de proveniência vira `@created`,
    datas de proveniência em formatos antigos são convertidas (sem fuso, UTC com aviso), `%auto`
    sem tipo vira `int` quando os valores são inteiros, e os avisos do arquivo gerado são
    repassados.
  - Revisada em 2026-11-29: RN-34 dizia "na ordem de chegada" para campos não declarados; a
    entrada é um mapa, então a ordem é alfabética.

- D-13: O `import` de CSV e JSON continua deduzindo o esquema, agora gravando `%field`. A dedução
  passa a usar os tipos novos (`decimal` no lugar de `real`; listas sempre `list`). As formas
  restritas ao GNU (`gnuInt`, `gnuReal`) somem.

## Riscos

- **Tamanho da etapa de troca:** o código passa muitas horas sem compilar. Mitigação: o `arec` e
  o `legacy` ficam prontos e testados antes; a troca segue pacote a pacote, de baixo para cima
  (`schema`, `agent`, `query`, `render`, `ops`, `store`, `cli`, `mcp`), com `go build` de cada
  pacote ao terminar.
- **Preservação byte a byte com indentação:** blocos `|` com linha em branco e CRLF são o ponto
  mais frágil. Mitigação: fuzz de ida e volta no `arec` e casos explícitos (CA-3, CA-5).
- **Regras que só existiam nos testes:** ao portar as fixtures, algum comportamento pode sumir sem
  ninguém perceber. Mitigação: portar teste por teste, sem apagar nenhum que não seja GNU, e
  conferir a contagem de testes antes e depois.
- **Desempenho:** o `perf_test` (10 mil registros) precisa continuar passando no mesmo limite.
- **Nomes `@` em filtros na shell:** `-w '@created >= ...'` precisa de aspas. Já é o caso com os
  outros operadores, mas a documentação deve mostrar.

## Ordem de construção

1. `internal/arec`: parser, escritor, `Set`/`Append` e fuzz. Compila e passa sozinho.
2. `internal/legacy`: cópia enxuta do `rec` e da leitura de descritores. Compila sozinho.
3. Troca da base: `schema` → `agent` → `query` → `render` → `ops` → `store` → `cli`/`mcp`, com
   os testes portados e o `rec` removido. Fim da etapa: `go test ./...` passa.
4. `import` de `.rec` e saída `.arec` para CSV e JSON.
5. CI sem recutils; `testdata`.
6. Benchmark (CA-17) e conversão do piloto em rascunho (CA-15).
7. Doc viva, README, CHANGELOG 0.4.0, revisão contra a spec, rastreabilidade e arquivamento.

Commits sugeridos: um por item da ordem acima. O item 3 é um commit só, por não compilar no meio.
