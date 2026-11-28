# Plano: agentrec — MVP

> Status: **aprovado** em 2026-11-27.

Spec: [agentrec-mvp.spec.md](agentrec-mvp.spec.md)

## Abordagem

Um único executável em Go com três camadas:

1. **Núcleo do formato** (`internal/rec`): um parser **sem perdas** de recfile. Ele guarda o
   texto original de cada bloco (registro, descritor, comentário, linhas em branco), para que o
   arquivo possa ser regravado byte a byte quando nada mudou (RN-1, RN-3). Só os registros
   marcados como alterados são reescritos no formato canônico (RN-4).
2. **Operações** (`internal/ops`): `describe`, `query`, `count`, `insert`, `update`, `delete` e
   `validate`, implementadas uma vez só sobre o núcleo, o esquema (`internal/schema`) e o motor
   de consulta (`internal/query`). Toda escrita segue o mesmo ciclo dentro de uma trava de
   arquivo: ler, calcular hash, aplicar, validar o resultado inteiro (tudo ou nada), conferir
   o hash, gravar de forma atômica.
3. **Interfaces finas**: CLI (`internal/cli`) e servidor MCP via stdio (`internal/mcp`). Ambas
   só traduzem argumentos para as mesmas chamadas de `internal/ops`, o que garante
   comportamento idêntico (RN-10).

O benchmark em Python passa a falar com o servidor MCP real por um cliente MCP, usando as
descrições de ferramenta que o próprio servidor publica. Assim, o CA-20 testa também os textos
que o modelo lê.

## Arquivos/módulos afetados

Tudo novo; nenhum código existente é alterado além do benchmark.

```
go.mod                         módulo "agentrec" (caminho definitivo quando o repositório for publicado)
cmd/agentrec/main.go           ponto de entrada
internal/rec/                  parser sem perdas, documento, escrita canônica, escapes
internal/schema/               descritores -> esquema compilado; tipos; validação; %auto
internal/query/                condições, filtro, ordenação, projeção
internal/agent/                proveniência, expiração, substituição (RN-22..26, RN-32)
internal/store/                leitura, hash, trava, gravação atômica, conflito
internal/ops/                  as 7 operações; mensagens de erro
internal/render/               saídas recview, rec e json
internal/cli/                  comandos e flags
internal/mcp/                  servidor MCP (stdio) e descrições das ferramentas
testdata/                      arquivos de exemplo e golden files
.github/workflows/ci.yml       testes em Linux, Windows e macOS; recfix no Linux e macOS
.goreleaser.yaml               binários para 3 sistemas x 2 arquiteturas
benchmark/bench/mcp_backend.py adaptador do benchmark para o servidor MCP
```

## Modelo de dados e contratos

### Documento (internal/rec)

```go
type Document struct {
    Blocks     []Block  // na ordem do arquivo
    LineEnding string   // "\n" ou "\r\n", detectado na leitura (RN-5)
}
type Block struct {
    Kind   BlockKind // Comment, Blank, Descriptor, Record
    Raw    []byte    // texto original exato, incluindo final de linha
    Fields []Field   // vazio para Comment/Blank
    Line   int       // linha inicial (para mensagens de validate)
    Dirty  bool      // true => reescrever em formato canônico
}
type Field struct{ Name, Value string } // Value já sem "+ " e com "\" de continuação resolvido
```

Os tipos de registro (*record sets*) são uma visão sobre os blocos: um descritor `%rec` e os
registros até o próximo `%rec`. A escrita percorre os blocos e emite `Raw` quando o bloco não
foi alterado, ou a forma canônica quando foi. Registros novos são inseridos depois do último
registro do seu tipo.

**Forma canônica (RN-4):**
- ordem dos campos: a ordem original para os campos existentes; campos novos vêm em seguida,
  na ordem em que aparecem no tipo; os campos de proveniência ficam por último;
- uma linha `Nome: valor` por campo, e valores multilinha com `+ ` em cada linha seguinte;
- campos repetidos ficam em linhas consecutivas.

### Campos de agente (RN-22..26, RN-32)

| Função | Descritor | Campo padrão | Tipo |
|---|---|---|---|
| ator da criação | `%agentrec_created_by` | `Created_by` | line |
| data da criação | `%agentrec_created_at` | `Created_at` | date (RFC 3339 com fuso) |
| ator da última alteração | `%agentrec_updated_by` | `Updated_by` | line |
| data da última alteração | `%agentrec_updated_at` | `Updated_at` | date |
| expiração | `%agentrec_expires` | `Expires` | date com fuso obrigatório |
| substituição | `%agentrec_supersedes` | `Supersedes` | rec (mesmo tipo) |

O descritor tem como valor o nome do campo (ex.: `%agentrec_expires: Validade`). Sem o
descritor, vale o campo padrão (ver D-4).

### Condições (internal/query)

```json
{"field": "Status", "op": "eq|ne|contains|word|missing|present|gt|lt", "value": "pendente"}
```

Na CLI: `-w 'Status = pendente'`, `-w 'Porta > 1000'`, `-w 'Tags has infra'`,
`-w 'Texto ~ redis'` (contém), `-w 'Texto word CI'`, `-w 'Prazo missing'`,
`-w 'Prazo present'`. A flag pode ser repetida e as condições combinam com E.

### recview (RN-14)

```
Fato[3/37]{Id|Texto|Tags}
f1|Usa Go 1.23\nem produção|infra;dados
f2|Valor com \| barra|
f3|Texto|seg\;urança
```

O cabeçalho é `Tipo[mostrados/total]{campos}`, ou `Tipo[total]{…}` quando todos foram
mostrados. Os escapes são `\\`, `\|`, `\;` e `\n`. Campo ausente fica vazio. Por padrão são
mostrados só os campos que aparecem em algum dos registros retornados.

### Ferramentas MCP

`describe`, `query`, `count`, `insert`, `update`, `delete` e `validate`, com os parâmetros
`file` (obrigatório só quando o servidor serve mais de um arquivo), `type` (RN-20), `where`
(lista de condições), `fields`, `sort`, `limit`, `include_expired`, `include_superseded`,
`record`, `set`, `append` e `actor`.

### CLI

```
agentrec describe ARQ
agentrec query    ARQ [-t TIPO] [-w COND]... [-f CAMPOS] [--sort CAMPO] [--limit N]
                      [--format recview|rec|json] [--include-expired] [--include-superseded]
agentrec count    ARQ [-t TIPO] [-w COND]...
agentrec insert   ARQ [-t TIPO] (-s CAMPO=VALOR... | --json OBJ) [--actor ATOR]
agentrec update   ARQ [-t TIPO] -w COND... [--set CAMPO=VALOR]... [--append CAMPO=VALOR]... [--actor ATOR]
agentrec delete   ARQ [-t TIPO] -w COND...
agentrec validate ARQ
agentrec mcp      ARQ...            # servidor MCP via stdio
```

O ator vem de `--actor`; se ausente, da variável `AGENTREC_ACTOR`; no MCP, por padrão, do
`clientInfo.name` do cliente (RN-22). Códigos de saída: 0 sucesso; 1 erro de uso ou de
validação; 2 conflito ou arquivo travado (pode repetir); 3 erro interno.

## Decisões

- D-1: Go 1.27, executável estático (`CGO_ENABLED=0`), distribuído com goreleaser para
  linux/darwin/windows × amd64/arm64.
  - Alternativas descartadas: Rust (mais esforço para chegar ao MVP); Python ou Node com
    empacotador (executáveis grandes e partida lenta, ruim para uma CLI chamada a cada
    operação).
  - Motivo: binário único sem runtime (RN-31), compilação cruzada trivial, partida rápida e
    SDK oficial de MCP.

- D-2: Parser próprio em Go, sem usar a `librec` do GNU.
  - Alternativas descartadas: ligar à `librec` via cgo; chamar `recsel`/`recins` como
    subprocesso.
  - Motivo: a cgo quebra a compilação cruzada e o binário único; a `librec` é GPLv3, o que
    imporia essa licença ao agentrec; e nenhuma das duas preserva bytes de registros não
    tocados (RN-3). O GNU recutils continua sendo usado nos testes, como referência.

- D-3: Condições estruturadas (JSON no MCP e uma minigramática `CAMPO OP VALOR` na CLI), em
  vez da linguagem de expressões do `recsel -e`.
  - Alternativas descartadas: a linguagem do `recsel`; um subconjunto de SQL.
  - Motivo: no benchmark, condições estruturadas tiveram 100% de acerto com os dois modelos;
    uma linguagem textual abre espaço para erro de sintaxe e de escape.

- D-4: Identificadores, nomes de ferramentas, descrições MCP, mensagens de erro e nomes de
  campo padrão **em inglês**; documentação em pt-br. Confirmada pelo usuário em 2026-11-27.
  - Alternativas descartadas: tudo em português; mensagens traduzíveis no MVP.
  - Motivo: os modelos foram mais treinados com ferramentas em inglês, o padrão do recfile e
    da comunidade é inglês, e isso facilita publicar como open source. Os nomes de campo do
    usuário continuam livres (`Validade` em vez de `Expires`, via descritor).

- D-5: Recursos de agente ligados pelos campos padrão ou pelos descritores `%agentrec_*`
  (RN-32). A proveniência é gravada em toda escrita feita pelo agentrec, mesmo em arquivos que
  ainda não declaram os descritores.
  - Alternativas descartadas: exigir a declaração explícita para ativar.
  - Motivo: a spec exige proveniência sempre (RN-22). Um campo `Expires` já existente no
    arquivo do usuário passa a ser tratado como expiração; isso fica documentado, e o usuário
    pode apontar o descritor para outro nome.

- D-6: Gravação atômica: escrever num arquivo temporário no mesmo diretório, `fsync`, depois
  `os.Rename` sobre o original, preservando as permissões. No Windows, `os.Rename` já
  substitui o destino; se o arquivo estiver aberto e bloqueado por outro programa, a operação
  tenta de novo com espera crescente por até 2 s e depois falha com código 2.
  - Alternativas descartadas: gravar direto no arquivo (deixa o arquivo pela metade se o
    processo for interrompido).
  - Motivo: RN-28.

- D-7: Trava num arquivo auxiliar `ARQ.lock` (biblioteca `gofrs/flock`: `flock` no Unix,
  `LockFileEx` no Windows). Uma escrita espera até 5 s pela trava (configurável) e depois
  falha com código 2. Leituras não usam trava.
  - Alternativas descartadas: travar o próprio arquivo de dados (o `rename` troca o inode e a
    trava se perde); trava por PID num arquivo comum (sobra trava quando o processo morre).
  - Motivo: RN-29.

- D-8: Detecção de edição externa: guardar o SHA-256 do conteúdo lido; antes do `rename`,
  ainda com a trava, ler de novo e comparar. Se mudou, a escrita é abortada com código 2 e a
  mensagem "file changed since read; retry" (RN-30). O servidor MCP relê o arquivo a cada
  chamada (RN-27).
  - Alternativas descartadas: comparar só a data de modificação (pouco confiável em alguns
    sistemas de arquivos e no WSL).
  - Motivo: editores não respeitam a trava; o hash detecta a edição de qualquer forma.

- D-9: Servidor MCP com o SDK oficial `github.com/modelcontextprotocol/go-sdk` v1.8.0, via
  stdio. `agentrec mcp ARQ...` serve um ou mais arquivos; com mais de um, as ferramentas
  exigem o parâmetro `file`.
  - Alternativas descartadas: `mark3labs/mcp-go` (não oficial); transporte HTTP (fora do
    escopo).
  - Motivo: manutenção oficial e compatibilidade com os clientes MCP.

- D-10: Datas: o agentrec interpreta ISO 8601/RFC 3339 (data, ou data e hora com ou sem fuso)
  para validar e comparar. Valores de campos `date` em outros formatos aceitos pelo GNU (ex.:
  `Tue, 27 Nov 2026`) **não** são erro: `validate` os informa como aviso ("not checked") e eles
  não satisfazem `gt`/`lt`. Campos de expiração exigem fuso (RN-24).
  - Alternativas descartadas: reimplementar o `getdate` do GNU (grande e ambíguo).
  - Motivo: não rejeitar arquivos que o GNU aceita, sem assumir a complexidade inteira.

- D-11: Tipo `regexp`: usa o `regexp` do Go (RE2). Padrões que o RE2 não suporta (por exemplo,
  referências para trás) viram aviso "not checked" em `validate`, e não erro.
  - Motivo: o GNU usa POSIX ERE; quase tudo é compatível, e o resto não deve bloquear o uso.

- D-12: `%auto`: em campo `int`, o maior valor existente + 1; em `uuid`, um UUID v4; em `date`,
  o momento atual com fuso. Em campos sem tipo, a sequência inteira, como no GNU.
  - Motivo: RN-6 e CA-22.

- D-13: Testes de compatibilidade (CA-1, CA-2) usam o `recfix` instalado no CI e um corpus de
  exemplos baixado da distribuição do GNU recutils durante o teste, sem ser copiado para o
  repositório. Localmente, os testes que dependem do `recfix` são pulados se ele não estiver
  instalado.
  - Motivo: evitar trazer arquivos GPL para o repositório, mantendo o GNU como referência.

- D-14: O CA-20 roda o benchmark pelo pacote `mcp` do Python (cliente stdio), usando as
  ferramentas que o servidor declara. O protótipo `bench/store.py` continua existindo para
  comparação.
  - Motivo: testar o produto completo, inclusive as descrições de ferramenta que o modelo lê.

### Decisões tomadas durante a implementação (2026-11-27)

- D-15: Quando o tipo tem `%allowed`, a primeira escrita do agentrec acrescenta os campos de
  proveniência a uma nova linha `%allowed` do descritor.
  - Motivo: sem isso, o arquivo gravado deixaria de ser aceito pelo `recfix` (RN-2). Coberto
    por `ops_test.go` › `TestAllowedGetsProvenance` e `TestAgentFieldsGNU`.

- D-16: As escritas trabalham sobre uma cópia do documento (`Document.Clone`) e só a
  aproveitam se não surgir nenhum erro novo de validação. Os erros são comparados por
  identidade (tipo, conteúdo do registro, campo, regra e mensagem), sem considerar o número da
  linha.
  - Motivo: tudo ou nada (RN-7) sem que erros antigos em registros editados à mão bloqueiem
    escritas que não mexem neles.

- D-17: Campos desconhecidos (que não aparecem nos descritores nem nos dados) são recusados
  em escritas, exceto num tipo ainda "aberto" (sem campos declarados e sem registros). Um campo
  novo precisa ser declarado no descritor primeiro.
  - Motivo: os casos de borda da spec (campo desconhecido é recusado); evita erros de digitação
    do agente.

- D-18: Esquema das ferramentas MCP enxuto, porque ele é enviado ao modelo a cada turno:
  - sem o parâmetro `file` quando o servidor serve um só arquivo;
  - `include: ["expired", "superseded"]` no lugar de duas flags;
  - `op` como enum e descrições curtas.

  Com isso, a definição das ferramentas de leitura caiu de 844 para cerca de 600 tokens.
  - Revisa a D-9 quanto à forma dos parâmetros; a CLI mantém `--include-expired` e
    `--include-superseded`.

- D-19: Limite padrão de 100 registros em `query`, igual na CLI e no MCP. O cabeçalho do
  recview informa `mostrados/total`.

- D-20: Na CLI, `\n` dentro de um valor vira quebra de linha (`-s Text=linha1\nlinha2`).
  - Motivo: shells não facilitam passar valores multilinha.

- D-21: A trava fica em `ARQ.lock`, ao lado do arquivo de dados, e não é apagada depois de
  usada, porque apagá-la abre condição de corrida. Projetos que usam o agentrec devem pôr
  `*.lock` no `.gitignore`.

- D-22: O `describe` só explica expiração e substituição quando o tipo usa esses campos; os
  campos de proveniência são sempre mencionados numa linha curta.
  - Motivo: economia de tokens no início da sessão (CA-8: 168 tokens para o dataset `memoria`).

### Revisões após a revisão independente (tarefa 29, 2026-11-27)

- D-17 revisada: campos desconhecidos só são recusados quando o tipo tem descritor **e** já
  tem registros. Arquivos sem descritor aceitam campos novos (RN-9), e um tipo recém-declarado
  aceita os campos do primeiro registro.
- D-23: `update` e `delete` também ignoram registros expirados e substituídos, por coerência
  com `count`/`query`. Quando há registros ocultos que satisfariam o filtro, a resposta avisa
  quantos são e como incluí-los (RN-21).
- D-24: um registro só esconde o que substituiu enquanto ele próprio não expirou.
- D-25: no valor de um campo, só **um** espaço ou tab depois de `:` é descartado, como faz o GNU
  recutils (antes todos eram descartados). Valores podem começar com espaços. Coberto por
  `TestGNUValueSemantics`.
- D-26: `contains` num campo repetido testa o item inteiro (sem diferenciar maiúsculas); em
  texto, testa substring (RN-12).
- D-27: registros sem descritor, num arquivo com vários tipos, são acessados com o tipo
  `(untyped records)`.
- D-28: o tempo de espera pela trava é configurável pela variável `AGENTREC_LOCK_TIMEOUT`
  (D-7).
- D-29: no MCP, `file` aceita o caminho exato ou o nome do arquivo; se o nome for ambíguo, a
  chamada é recusada.
- Limitações conhecidas, mantidas de propósito:
  - uma edição externa feita entre a última conferência do hash e o `rename` ainda pode ser
    sobrescrita (janela de poucos milissegundos);
  - no recview, campo ausente e campo vazio aparecem iguais (os formatos `rec` e `json`
    diferenciam);
  - na CLI não dá para gravar o texto literal `\n` (use `--json`).

### Revisões de 2026-11-28

- D-30: a CLI passa a usar o **Cobra** (`spf13/cobra` v1.10.2) no lugar do pacote `flag`.
  - Ganhos: flags em qualquer posição (antes ou depois de FILE), `--help` por comando,
    autocompletar (`agentrec completion bash|zsh|fish|powershell`) e, no futuro, geração de
    páginas dos comandos para o site em Astro/Starlight.
  - Mantidos: os códigos de saída (0/1/2/3), as mensagens e a função `cli.Run`, usada pelos
    testes.
  - Motivo: pedido do usuário; o pacote `flag` havia sido escolhido só para evitar
    dependências.
- D-31: desempenho.
  - As escritas validam o original só quando a cópia editada tem erros (antes validavam
    sempre as duas versões).
  - A inferência de tipos faz uma checagem rápida antes de tentar converter números e datas.
  - O nome de campo é validado sem regex.

  Medido em `BenchmarkQuery10k`: de 252 ms para 76 a 150 ms por operação, com metade das
  alocações. O ambiente WSL tem bastante variação entre execuções.
- O projeto mudou de `~/Lab/recfile` para `~/Personal/agentrec` e passou a ser versionado no
  repositório privado `darley-raffael/agentrec`. O módulo Go passou de `agentrec` para o
  caminho definitivo `github.com/darley-raffael/agentrec`, como o plano previa.

## Riscos

- **Fidelidade do parser à gramática do GNU** (comentários dentro de registros, `\` no fim de
  linha, descritores remotos `%rec: Tipo arquivo`, valores vazios). Mitigação: corpus do GNU,
  teste de ida e volta com *fuzzing* (`go test -fuzz`) e comparação com o `recfix`.
- **Diferenças de semântica com o GNU** (datas, regex, comparações). Mitigação: D-10 e D-11
  avisam em vez de rejeitar; as diferenças ficam documentadas.
- **Windows**: editor com o arquivo aberto pode impedir o `rename`. Mitigação: D-6 (novas
  tentativas e erro claro) e CI no Windows.
- **Mudanças no SDK de MCP** (o projeto está na versão 1.x e ainda lança pré-versões).
  Mitigação: isolar em `internal/mcp` e fixar a versão.
- **Descrições de ferramenta mudam o acerto dos modelos.** Mitigação: CA-20 no benchmark a cada
  mudança em `internal/mcp`.

## Ordem de construção

1. Esqueleto: `go.mod`, `cmd/agentrec`, CI com a matriz de sistemas.
2. `internal/rec`: parser sem perdas e escrita; ida e volta idêntica (CA-1 sem o `recfix`).
3. Compatibilidade com o GNU: corpus e `recfix` no CI (CA-1 completo, D-13).
4. `internal/schema`: descritores, tipos, `%typedef`, validação e `validate` (RN-6..9, CA-5,
   CA-7, CA-23).
5. `internal/query` e `internal/render`: condições, ordenação (`%sort`), projeção, limite,
   recview/rec/json (RN-12..15, CA-9, CA-10, CA-24).
6. Escritas em memória: `insert`/`update`/`delete`, conversão de tipos, `%auto`, tudo ou
   nada, forma canônica (RN-3, RN-4, RN-7, RN-16..19, CA-3, CA-6, CA-11, CA-12, CA-22).
7. `internal/agent`: proveniência, expiração e substituição (RN-22..26, RN-32, CA-14..16, CA-2).
8. `internal/store`: trava, gravação atômica, hash, LF/CRLF (RN-5, RN-27..30, CA-4, CA-18).
9. CLI (RN-10, RN-20, RN-21, CA-13).
10. Servidor MCP (RN-10, CA-17).
11. Desempenho com 10 mil registros (CA-21).
12. Benchmark contra o MCP (CA-20).
13. goreleaser e testes nos 3 sistemas (RN-31, CA-19).
