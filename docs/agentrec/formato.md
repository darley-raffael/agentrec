---
title: Formato
description: Como o agentrec lê, valida e grava recfiles.
---

# Formato

## Compatibilidade com o GNU recutils

- O agentrec lê qualquer recfile válido. Isso inclui vários tipos de registro, comentários
  (`#`), continuação de linha com `+ ` ou com `\` no fim da linha, e todos os descritores `%`.
- Todo arquivo gravado pelo agentrec continua válido para o `recfix`. Os testes verificam isso
  com a suíte de exemplos do próprio GNU recutils.
- No valor de um campo, o agentrec descarta só **um** espaço ou tab depois de `:`, como faz o
  GNU (`A:   x` tem valor `"  x"`).
- O conteúdo é UTF-8. Finais de linha LF e CRLF são aceitos e preservados; arquivos novos usam
  LF.

## Preservação do que não mudou

Uma escrita altera só os registros afetados. Registros não tocados, comentários, ordem e
formatação feita à mão ficam idênticos, byte a byte. Registros novos ou alterados são escritos
na **forma canônica**:

- um campo por linha;
- os campos existentes mantêm a posição; campos novos entram antes dos de proveniência;
- texto multilinha usa `+ ` a partir da segunda linha;
- campos repetidos (listas) ficam em linhas consecutivas;
- registros novos entram depois do último registro do mesmo tipo.

## Esquema e validação

O esquema vem dos descritores do próprio arquivo. Toda escrita é validada **antes** de ser
gravada: se qualquer registro resultante violar o esquema, nada é gravado, e a mensagem diz
qual registro, qual campo e qual regra, e como corrigir. Erros que já existiam em registros
não tocados (por exemplo, editados à mão) não bloqueiam escritas em outros registros; o
`validate` os aponta com a linha do campo.

| Descritor | O que o agentrec faz |
|---|---|
| `%rec` | Nome do tipo. Registros antes de qualquer `%rec` formam o tipo `(untyped records)`. |
| `%key` | Campo-chave: obrigatório, único entre registros, no máximo uma vez por registro. Em chave de tipo `int`, `real` ou `range`, a comparação é pelo valor numérico: `01` e `1` são a mesma chave. |
| `%mandatory` | Campos obrigatórios. |
| `%prohibit` | Campos proibidos. |
| `%allowed` | Lista dos **campos** permitidos no tipo (não de valores). |
| `%unique` | O campo aparece no máximo uma vez por registro. |
| `%singular` | O valor não pode se repetir entre registros. |
| `%size` | Quantidade de registros (`%size: <= 100`). |
| `%type`, `%typedef` | Tipos: `int`, `real`, `range`, `bool`, `date`, `enum`, `line`, `size`, `regexp`, `email`, `uuid`, `field` e `rec` (referência a outro tipo; a chave precisa existir). |
| `%auto` | `insert` gera o valor quando ele não é informado: maior inteiro + 1, UUID v4 ou data atual, conforme o tipo. |
| `%sort` | Ordem padrão dos resultados de `query`, sempre ascendente (como no GNU). O arquivo **não** é reordenado. Um valor que não é nome de campo (`-data`) é erro no `validate` e é ignorado pelo `query`; para ordem descendente, use `--sort -data` na consulta. Campo inexistente é aviso. |
| `%doc` | Descrição do tipo, mostrada no `describe`. |
| `%constraint`, `%confidential` | Preservados, mas não aplicados (aparecem como "not enforced" no `describe`). |
| `%agentrec_list` | Declara que um campo é lista; com separador, grava a lista numa linha só (ver abaixo). |
| `%agentrec_type` | Tipo dos itens de uma lista numa linha, com a sintaxe de `%type` (ver abaixo). |
| `%agentrec_nested` | Agrupa campos `Prefixo_x` num objeto na saída JSON (ver abaixo). |
| `%agentrec_derive` | Campo virtual calculado por regex a partir de outro campo (ver abaixo). |
| `%agentrec_doc` | Documenta um campo (`%agentrec_doc: Status situação do teste`) ou um valor de `enum` (`%agentrec_doc: Status.regra confirmada várias vezes`); o `describe` mostra. |
| `%agentrec_ref` | Referência à chave de um tipo em outro arquivo (ver [Recursos para agentes](recursos-de-agente.md#referências-entre-arquivos)). |
| `%agentrec_*` | Recursos para agentes (ver [Recursos para agentes](recursos-de-agente.md)). |

Diferenças assumidas em relação ao GNU:

- **Datas:** o agentrec entende ISO 8601/RFC 3339. Datas em outros formatos aceitos pelo GNU
  geram aviso ("not checked"), não erro, e não entram em comparações `gt`/`lt`.
- **Regex:** usa RE2 (o pacote `regexp` do Go). Padrões que o RE2 não suporta, como
  referências para trás, geram aviso.
- **Validação mais estrita:** o agentrec valida referências `rec`, que o `recfix` não confere.
  Um arquivo válido para o agentrec continua válido para o GNU.

## Campos desconhecidos

Num tipo **com** descritor e com registros, uma escrita só pode usar campos que aparecem nos
descritores ou nos dados; um campo novo precisa ser declarado primeiro no `%rec`, por exemplo
com `%type` ou `%allowed`. Isso evita erros de digitação do agente. Arquivos sem descritor, e
tipos recém-declarados ainda sem registros, aceitam qualquer campo.

## Listas

Por padrão, uma lista é um campo repetido, uma linha por item. O descritor `%agentrec_list`
declara a lista no esquema:

```rec
%rec: Fato
%agentrec_list: Fontes
%agentrec_list: Tags ,

Id: f1
Fontes: reunião de 12/11
Tags: infra, dados, decisão
```

- `%agentrec_list: Fontes` (sem separador): continua um item por linha, mas o JSON sempre devolve
  array, mesmo com um item só, e o `describe` mostra o campo como lista.
- `%agentrec_list: Tags ,` (com separador): a lista é gravada numa linha só. Filtros, tipos e
  `enum` (por item), `append`, `aggregate` e `expand` veem os itens. `Tags:` vazio é uma lista
  vazia (`[]` no JSON, casa com `present`), diferente de campo ausente.
- Um valor com o separador vira vários itens: `-s Tags=infra,dados` equivale a repetir o `-s`
  (no MCP, `"Tags": "infra,dados"` também). Linhas repetidas à mão são lidas juntas e viram uma
  linha só na próxima escrita do campo; registros não alterados não são reformatados.
- Para o GNU recutils, a lista numa linha é um texto comum. Por isso o tipo dos itens não vai em
  `%type` (o GNU conferiria a linha inteira e recusaria o arquivo), e sim em
  `%agentrec_type: Tags enum infra dados decisão`, que só o agentrec lê. Um `%type` diferente de
  `line` numa lista numa linha é erro de esquema.
- Com separador de vários caracteres (`%agentrec_list: Notas ::`), um item que começa ou termina
  com parte do separador é recusado. Itens vazios não são gravados.

## Campos derivados

Chaves compostas, como `C007@24h`, costumam carregar informação que se quer filtrar ou agrupar.
Em vez de repetir `Item: C007` em todo registro, declare um campo derivado:

```rec
%rec: Leitura
%key: Id
%agentrec_derive: Item Id ^([^@]+)@
%agentrec_derive: Horas Id @(\d+)h
%agentrec_type: Horas int
```

- O valor é o primeiro grupo de captura da regex (RE2) aplicada ao campo de origem, ou o trecho
  casado quando não há grupo. Sem casamento, o campo fica ausente no registro.
- Vale em `-w`, `-f`, `--sort`, `aggregate --group-by` e `--nearest`/`--per`, e aparece no
  `describe`. Só sai no resultado quando é projetado (`-f Id,Item`).
- O tipo pode ser declarado com `%agentrec_type`; sem isso, é inferido dos valores.
- O campo nunca é gravado: escrever nele é recusado e um registro que o tenha gravado é erro no
  `validate`. Para migrar um arquivo que já tinha o campo gravado, remova-o com
  `update -w 'Item present' --unset Item`.

## Dados aninhados

O formato é plano. Objetos aninhados enviados pelo MCP ou pela CLI (`--json`) são achatados em
`Pai_filho`, por exemplo `Opcoes.timeout_ms` vira `Opcoes_timeout_ms`.

Com `%agentrec_nested: Opcoes`, a saída `json` reconstrói o objeto: `Opcoes_timeout_ms: 30` sai
como `"Opcoes": {"timeout_ms": "30"}`. Declarar também `Opcoes_rede` gera objeto dentro de
objeto. Filtros, `fields`, `sort` e escritas continuam com os nomes achatados
(`-w 'Opcoes_timeout_ms > 10'`).

Listas são campos repetidos e só guardam valores simples (texto, número, booleano). Uma
lista dentro de lista, ou uma lista de objetos, é recusada com erro; para isso, use outro tipo
de registro e uma referência `rec`.
