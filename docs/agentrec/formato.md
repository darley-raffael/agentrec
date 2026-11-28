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
| `%sort` | Ordem padrão dos resultados de `query`. O arquivo **não** é reordenado. |
| `%doc` | Descrição do tipo, mostrada no `describe`. |
| `%constraint`, `%confidential` | Preservados, mas não aplicados (aparecem como "not enforced" no `describe`). |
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

## Dados aninhados

O formato é plano. Objetos aninhados enviados pelo MCP ou pela CLI (`--json`) são achatados em
`Pai_filho`, por exemplo `Opcoes.timeout_ms` vira `Opcoes_timeout_ms`.

Listas são campos repetidos e só guardam valores simples (texto, número, booleano). Uma
lista dentro de lista, ou uma lista de objetos, é recusada com erro; para isso, use outro tipo
de registro e uma referência `rec`.
