# Plano: listas declaradas e objetos no JSON

> Status: **aprovado** em 2026-11-28 (decisões tomadas pelo agente por delegação do usuário;
> revisar as `D-n`). Spec: [listas-e-objetos.spec.md](listas-e-objetos.spec.md).

## Abordagem

1. **Camada de leitura de valores:** `schema.Values(r, campo)` e `schema.Present(r, campo)`
   substituem o acesso direto a `rec.Block.GetAll`/`Get` fora do pacote `rec` (19 pontos em
   `query`, `render`, `schema/validate`, `ops` e `agent`). Primeiro a troca, sem mudança de
   comportamento; a suíte atual é a rede.
2. **`%agentrec_list`:** o schema guarda a declaração e o separador; `Values` divide o estilo numa
   linha; `render.JSON` e `describe` passam a usar a declaração.
3. **Escrita:** `schema.Encode(campo, itens)` produz as linhas a gravar no estilo declarado; o
   `set`/`append` do `update`/`upsert` e o `insert` passam por ele, e `append` em lista numa linha
   lê os itens atuais e regrava a linha.
4. **`%agentrec_nested`:** pós-processamento do objeto de cada registro na renderização JSON.

## Arquivos/módulos afetados

| Arquivo | Mudança |
|---|---|
| `internal/schema/schema.go` | Descritores; `Lists`, `Nested`; `Values`, `Present`, `Encode`, `IsList` |
| `internal/schema/validate.go` | Tipos, enum e referências por item |
| `internal/query/query.go` | Filtros por `Values`/`Present` |
| `internal/render/render.go` | `Values` por callback; arrays declarados; objetos aninhados |
| `internal/ops/*.go`, `internal/agent/agent.go` | Leitura por `Values`; escrita por `Encode` |
| `internal/ops/describe.go` | Lista e objeto no `describe` |

## Decisões

- D-1: O separador é o texto depois do nome no descritor, aparado; ao gravar, os itens são unidos
  pelo separador seguido de um espaço (`a, b`). Um item com o separador é recusado, em vez de
  criar um escape novo.
  - Motivo: não inventar sintaxe que o GNU não entende; a regra é simples de explicar ao modelo.
- D-2: A leitura de valores é centralizada em `schema.Values`/`Present`; o pacote `render` recebe
  a função de valores no `Table` (não importa `schema`).
- D-3: `append` numa lista numa linha regrava a linha inteira com os itens antigos e novos; num
  registro com o campo repetido à mão, as linhas são substituídas por uma só (RN-5).
- D-4: `%agentrec_nested` só afeta a saída `json` e o `describe` (RN-7); nos objetos de `expand`,
  vale a declaração do tipo referenciado.
- D-5: Validação por item: no estilo numa linha, `%type`, enum e referências conferem cada item;
  a linha do erro é a da linha do campo.

- D-6: Correções da revisão contra a spec (2026-11-28).
  - `%agentrec_type` para o tipo dos itens de lista numa linha (RN-10): o `recfix` recusava
    `Tags: a, b` com `%type: Tags enum ...`, quebrando a RN-9. `%type` (exceto `line`) numa lista
    numa linha virou erro de esquema.
  - `applyChanges` passou a devolver erro: um `append` numa lista com item de várias linhas
    apagava o campo, porque o erro do codificador era ignorado.
  - O codificador recusa itens que encostam no separador de vários caracteres e confere que a
    linha é lida de volta igual; itens vazios são descartados antes da conversão de tipo.
  - Declaração do separador com `strings.Fields` (aceita tab) e aviso para declaração dupla.
  - `%agentrec_nested` sem campos `Prefixo_x` no registro não tem efeito.

## Riscos

- **Troca dos 19 pontos de leitura:** feita primeiro e sozinha, com a suíte como rede.
- **`%unique` em lista repetida:** contradição de esquema, que o `describe` aponta.

## Ordem de construção

1. `Values`/`Present` sem mudança de comportamento.
2. `%agentrec_list` (declaração): JSON e `describe`.
3. Estilo numa linha: leitura e validação por item.
4. Estilo numa linha: escrita (`insert`, `set`, `append`, `upsert`).
5. `%agentrec_nested`.
6. Docs, `recfix`, revisão e arquivamento.
