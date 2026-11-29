---
title: Formato
description: Como é um arquivo .arec, o esquema e o que o agentrec valida.
---

# Formato

Um arquivo `.arec` é texto UTF-8 com um tipo de registro: o esquema no topo e os registros
embaixo, separados por linha em branco. Ele se inspira no recfile do GNU (`campo: valor`, um
registro por bloco), mas não é compatível com ele. Para converter um `.rec`, use
`agentrec import` (ver [Operações](operacoes.md#importar)).

```
%agentrec 1
# Antes de pauta/roteiro: agentrec query aprendizados.arec -w "status = testada-falhou"
%type Aprendizado
  doc: o que funciona e o que não funciona nos canais
%key chave
%sort -data

%field chave line
%field data date required
%field status enum required
  values:
    hipotese: não testada ou em teste
    regra: confirmada várias vezes
    descartada
%field licao text required
%field testes list ref
  record: leituras.arec
  broken: warn
  doc: leituras que provam a lição
%field origem ref
  record: canais.arec
  file: ../estudos/{}.md
  broken: warn

chave: camera-parada-rampa
data: 2026-11-24
status: regra
licao: Câmera parada no meio = curva em rampa
testes:
  - C004@44h
  - C002@48h
@created: 2026-11-24T10:00:00-03:00 agent:canal

chave: capa-contradicao
data: 2026-11-25
status: hipotese
licao: |
  Capa com contradição visível segura o clique,
  mas só quando o título não repete a contradição.
origem: ricks
@created: 2026-11-25T09:12:00-03:00 agent:canal
@updated: 2026-11-28T18:13:00-03:00 agent:revisao
```

## Arquivo

- A primeira linha que não é comentário é `%agentrec 1`, a versão do formato. Um arquivo sem
  ela, ou com versão maior que a suportada, é recusado com a explicação.
- Um arquivo guarda **um tipo**. O nome vem de `%type`; sem ele, é o nome do arquivo sem a
  extensão (`tarefas.arec` → `tarefas`).
- Linhas que começam com `#` são comentários, em qualquer lugar, e são preservadas. Não há
  comentário no fim de uma linha com conteúdo: ali o `#` faz parte do valor.
- Finais de linha LF e CRLF são aceitos e preservados; arquivos novos usam LF.
- O agentrec só lê e grava `.arec`. Um `.rec` é recusado, e a mensagem mostra o `import`.

## Registros

| Forma | Exemplo | Valor |
|---|---|---|
| Valor numa linha | `nome: valor` | o texto depois de `: ` (exatamente um espaço; os outros espaços fazem parte do valor) |
| Vazio | `nome:` | texto vazio, diferente de campo ausente |
| Texto em bloco | `nome: \|` e linhas com 2 espaços de indentação | as linhas sem a indentação, unidas por quebra de linha |
| Lista | `nome:` e linhas `  - item` | um item por linha |
| Proveniência | `@created: <data e hora> <ator>` | ver [Recursos para agentes](recursos-de-agente.md#proveniência) |

- Um campo aparece no máximo uma vez por registro. As linhas `@` ficam no fim do registro.
- A indentação é de dois espaços; tab na indentação é erro de sintaxe.
- Num bloco `|`, uma linha em branco faz parte do texto se a próxima linha com conteúdo estiver
  indentada; senão, ela encerra o bloco (e o registro). A linha em branco não precisa de
  espaços.
- O agentrec lê o arquivo sem depender do esquema. Erros de sintaxe (linha indentada solta,
  campo repetido, linha `@` fora do lugar) não impedem a leitura: o `validate` aponta cada um com
  a linha. Um registro com erro de sintaxe não é reescrito: uma escrita que o alteraria é
  recusada até ele ser corrigido à mão, para não perder as linhas que não foram lidas.
- Um BOM UTF-8 no início do arquivo é aceito e mantido.
- Nomes de campo seguem `[a-zA-Z][a-zA-Z0-9_]*` (sem acento nem hífen). Os valores aceitam
  qualquer UTF-8.

## Preservação do que não mudou

Uma escrita altera só os registros afetados. O cabeçalho, os comentários, a ordem e a formatação
feita à mão nos outros registros ficam idênticos, byte a byte. Registros novos ou alterados são
gravados na **forma canônica**:

- campos na ordem das declarações (um campo novo num registro existente entra depois do último
  campo declarado antes dele; os que já estavam não se movem);
- texto multilinha (e o valor `|`) em bloco `|`; espaços nas pontas de um valor de uma linha
  são preservados na própria linha;
- listas sempre em bloco, mesmo com um item;
- proveniência por último.

Um texto multilinha que termina com linha vazia é recusado na escrita, porque a linha final não
sobreviveria à leitura. Uma quebra de linha no fim do valor é descartada.

## Esquema

O cabeçalho tem diretivas que começam com `%`. Cada uma pode ter **propriedades** em linhas
indentadas logo abaixo (`nome: valor`). Para criar um arquivo ou mudar o esquema sem editar o
cabeçalho à mão, use `agentrec schema` (ver [Operações](operacoes.md#esquema)).

| Diretiva | O que faz |
|---|---|
| `%agentrec 1` | Versão do formato. Obrigatória, a primeira. |
| `%type Nome` | Nome do tipo. Propriedade: `doc`. |
| `%key campo` | Chave: obrigatória e única entre os registros. Chave numérica compara pelo valor (`01` = `1`). |
| `%sort campo -outro` | Ordem padrão do `query`; `-` para descendente. O arquivo não é reordenado. Campo inexistente é aviso. |
| `%field nome tipo [required] [unique]` | Declara um campo. `required`: obrigatório; `unique`: o valor não se repete entre registros. |

Diretivas e campos repetidos, e diretivas depois do primeiro registro, são erros de esquema. Um
arquivo **sem nenhum `%field`** aceita qualquer campo, como texto: serve para começar rápido.
Com pelo menos um `%field`, só os campos declarados são aceitos, nas escritas e no `validate`.
Os campos `@` não são declarados.

### Tipos

| Tipo | Aceita |
|---|---|
| `text` | qualquer texto, inclusive multilinha |
| `line` | texto sem quebra de linha |
| `int` | inteiro decimal, com sinal opcional |
| `decimal` | número com ponto (`72.6`); na entrada, aceita vírgula (`72,6`) e grava ponto |
| `bool` | `true` ou `false` (na entrada, `1` e `0` também) |
| `date` | `AAAA-MM-DD` |
| `datetime` | data e hora com fuso (RFC 3339): `2026-12-31T23:59:00-03:00` |
| `email`, `uuid` | o formato correspondente |
| `enum` | um dos valores de `values` |
| `ref` | referência a um registro de outro arquivo ou a um arquivo no disco |
| `list T` | lista de itens do tipo `T` (qualquer tipo, exceto `text` e `list`: um item tem uma linha) |

Um valor fora do tipo é erro, nunca aviso.

- A vírgula decimal vale nas escritas de campos `decimal` (não em listas, onde a vírgula separa
  itens) e nas condições de um valor só (`-w 'ficaram > 72,5'`). Em `in`/`nin`, a vírgula sempre
  separa valores; use ponto.
- Valores de `enum` aceitam letras de qualquer alfabeto, dígitos, `-` e `_`. São normalizados
  para NFC: `interação` digitado com acento combinante casa com o mesmo valor.

### Propriedades de um campo

| Propriedade | Para | O que faz |
|---|---|---|
| `doc: texto` | qualquer campo | Documenta o campo; o `describe` mostra. |
| `values:` | `enum` | Um valor por linha, `valor` ou `valor: documentação`. |
| `record: arquivo.arec` | `ref` | O valor é a chave de um registro nesse arquivo. |
| `file: padrão` | `ref` | O valor aponta para um arquivo no disco; `{}` no padrão é trocado pelo valor, e `*` casa qualquer trecho de um nome. |
| `broken: warn` | `ref` | Referência quebrada vira aviso, e não erro (`broken: error` é o padrão). |
| `derive: origem regex` | qualquer tipo | Campo calculado, nunca gravado (ver abaixo). |
| `role: expires` / `role: supersedes` | `datetime` / `ref` | Papel especial (ver [Recursos para agentes](recursos-de-agente.md)). |
| `auto:` | `int`, `uuid`, `date`, `datetime` | O `insert` gera o valor quando ele não vem: maior inteiro + 1, UUID v4 ou o momento atual. |

Propriedade desconhecida, ou que não cabe no tipo (`values` num `int`), é erro de esquema.

## Listas

Uma lista é declarada no tipo (`%field testes list ref`) e é sempre gravada em bloco:

```
testes:
  - C004@44h
  - C002@48h
```

- Com zero ou um item continua sendo lista: no `json`, sempre array. Lista vazia e campo
  ausente são a mesma coisa (a lista vazia não é gravada).
- Na entrada, `-s testes=C1,C2` (e o mesmo valor como texto no MCP) é dividido pela vírgula, e
  itens vazios são descartados. Para um item com vírgula, use `--json` ou um array no MCP.
- Um campo de lista escrito à mão numa linha só (`testes: C1`) é lido como um item e regravado
  em bloco na próxima escrita do registro; itens vazios (`  -`) são aviso no `validate` e somem
  na próxima escrita. Um campo que não é lista escrito em bloco é erro.
- Filtros, `enum`, `append`, `aggregate`, `--nearest --per` e `expand` tratam os itens um a um.

## Referências

```
%field origem ref
  record: canais.arec
  file: ../estudos/{}.md
  broken: warn
```

- `record:` aponta para a chave de outro `.arec` (ou do próprio arquivo). `file:` aponta para um
  arquivo no disco, com `{}` no lugar do valor. Os caminhos são relativos ao arquivo que declara
  (como um link Markdown); caminho absoluto também vale, e espaços funcionam.
- Com vários destinos, o valor é válido se casar com algum deles.
- Num destino `file:`, o valor pode ter subpastas (`analises/x.md`), mas não pode ser absoluto
  nem ter o segmento `..`: o padrão decide de que pasta o arquivo vem.
- O padrão aceita `*` para a parte do nome que o valor não carrega, como uma data:
  `file: ../estudos/*-{}.md` faz `primeiros-3s` encontrar `2026-11-26-primeiros-3s.md`. O `*`
  nunca atravessa pastas. Com `*`, o valor é válido se algum arquivo casar; se casarem vários, o
  `validate` avisa a ambiguidade. Num padrão com `*`, um valor com `*`, `?`, `[` ou `\` é
  recusado. `**`, `?` e `[` não valem no padrão.
- `validate` e toda escrita conferem cada valor (cada item, numa lista). Se o arquivo de um
  `record:` não pode ser lido, ou não tem `%key`, o resultado é um aviso ("not checked"), não
  erro. Sem contexto de arquivo, as referências também ficam "not checked".
- `query --expand campo` traz os registros referenciados (ver
  [Recursos para agentes](recursos-de-agente.md#referências-entre-arquivos)). Destinos `file:`
  não são expandidos.

## Campos derivados

Chaves compostas, como `C007@24h`, carregam informação que se quer filtrar ou agrupar. Em vez
de repetir `video: C007` em todo registro, declare um campo derivado:

```
%field chave line
%field video line
  derive: chave ^([^@]+)@
%field horas int
  derive: chave @(\d+)h
```

- O valor é o primeiro grupo de captura da regex (RE2) aplicada à origem, ou o trecho casado sem
  grupo. Sem casamento, o campo fica ausente no registro. O tipo declarado vale para o valor
  calculado (um valor fora dele é erro no `validate`).
- Vale em `-w`, `-f`, `--sort`, `aggregate --group-by` e `--nearest`/`--per`, e aparece no
  `describe`. Só sai no resultado quando é projetado (`-f chave,video`).
- Nunca é gravado: escrever nele é recusado, e um registro que o tenha gravado é erro no
  `validate` (remova com `update --unset video`). Um derivado não pode ser `required`, nem a
  chave, nem fazer parte de um ciclo.

## Dados aninhados

O formato é plano. Objetos aninhados enviados pelo MCP ou pela CLI (`--json`) são achatados em
`Pai_filho` (`Opcoes.timeout_ms` vira `Opcoes_timeout_ms`), e o campo achatado precisa estar
declarado. A saída `json` devolve os nomes achatados. Listas guardam só valores simples: uma
lista de listas ou de objetos é recusada; para isso, use outro arquivo e um `ref`.
