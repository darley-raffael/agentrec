---
title: Recursos para agentes
description: Proveniência, expiração e substituição de registros.
---

# Recursos para agentes

Os valores ficam em **campos comuns**, que o GNU recutils também consegue ler e consultar. Os
descritores `%agentrec_*` servem só para dizer qual campo cumpre cada papel. Sem eles, valem os
nomes padrão.

| Papel | Descritor | Campo padrão |
|---|---|---|
| ator da criação | `%agentrec_created_by` | `Created_by` |
| data da criação | `%agentrec_created_at` | `Created_at` |
| ator da última alteração | `%agentrec_updated_by` | `Updated_by` |
| data da última alteração | `%agentrec_updated_at` | `Updated_at` |
| expiração | `%agentrec_expires` | `Expires` |
| substituição | `%agentrec_supersedes` | `Supersedes` |

Os nomes dos descritores usam só letras, dígitos e `_`, porque o `recfix` rejeita hífen em
descritores desconhecidos.

```rec
%rec: Fato
%key: Id
%type: Validade date
%type: Substitui rec Fato
%agentrec_expires: Validade
%agentrec_supersedes: Substitui

Id: f2
Texto: Projeto usa Go 1.27
Substitui: f1
Validade: 2026-12-31T23:59:00-03:00
Created_by: agent:suporte
Created_at: 2026-11-27T15:04:05-03:00
```

## Proveniência

- `insert` grava o ator e a data e hora da criação; `update` grava os da última alteração, sempre
  em RFC 3339 com fuso.
- O ator vem do parâmetro, da variável `AGENTREC_ACTOR` ou, no MCP, do nome do cliente. Sem
  ator, a escrita é recusada.
- Os campos de proveniência não podem ser escritos diretamente.
- Registros sem proveniência, criados à mão, continuam válidos.
- Se o tipo tem `%allowed`, a primeira escrita acrescenta os campos de proveniência ao
  `%allowed`, para o arquivo continuar válido no GNU.

## Expiração

- Valor obrigatoriamente com data, hora e fuso (`2026-12-31T23:59:00-03:00`). Sem fuso, é erro
  de validação.
- Registros expirados não aparecem em `query`, `count`, `update` nem `delete`, a menos que sejam
  incluídos explicitamente (`--include-expired`, ou `include: ["expired"]` no MCP). Quando há
  registros ocultos que satisfariam o filtro, `update` e `delete` avisam quantos são.

## Substituição

- Um registro declara, pela chave, os registros que ele substitui. O campo pode se repetir para
  substituir vários.
- O substituído fica oculto, da mesma forma que os expirados (`--include-superseded`).
- Se o substituto expirar, o registro antigo volta a aparecer.
- Uma chave inexistente, um ciclo (A substitui B, B substitui A) ou um registro que substitui a
  si mesmo são erros de validação, e a escrita que os criaria é recusada.
- Exige `%key` no tipo; sem chave, a substituição gera só um aviso.

## Referências entre arquivos

`%type: Campo rec Tipo` referencia um tipo do mesmo arquivo. Para referenciar outro arquivo, use
o descritor `%agentrec_ref`, que o GNU recutils ignora:

```rec
%rec: Aprendizado
%key: Id
%agentrec_ref: Origem canais.rec Canal
%agentrec_ref: Testes leituras.rec

Id: camera-parada
Origem: ricksclips
Testes: C004@44h
Testes: C002@48h
```

- Com `warn` no fim (`%agentrec_ref: Testes leituras.rec Leitura warn`), referências quebradas
  desse campo são avisos: o `validate` lista e as escritas passam. Serve para adotar referências
  aos poucos num banco que já tem referências antigas quebradas. Para barrar referências
  quebradas novas num pre-commit ou CI, use `validate --max-warnings N` (ou `--strict`).
- O caminho é relativo ao diretório do arquivo que tem o descritor (como um link Markdown);
  caminho absoluto também vale. O tipo pode ser omitido quando o outro arquivo tem um tipo só.
- `validate` e toda escrita conferem que cada valor existe como chave no outro arquivo. Se o
  arquivo não existe, ou o tipo não tem `%key`, o resultado é um aviso ("not checked"), não erro.
- `query --expand Origem,Testes` (MCP: `expand`) traz os registros referenciados: no `json`, como
  objetos no lugar do valor; no `recview` e no `rec`, em tabelas depois da principal
  (`Canal@canais.rec[1]{...}`), sem repetição. Também funciona com `%type: Campo rec Tipo`.
- Se o outro arquivo não pode ser lido, o `expand` mantém os valores como texto (o `validate`
  avisa). Com projeção (`--fields`), o campo expandido precisa estar nela.
- O caminho de `%agentrec_ref` pode apontar para qualquer arquivo legível, inclusive fora dos
  arquivos servidos pelo MCP.
- A referência reversa ("quem cita esta leitura?") é uma consulta comum no tipo que referencia:
  `agentrec query aprendizados.rec -w 'Testes has C007@48h'`.
