# Plano: ajustes do piloto

> Status: **aprovado** em 2026-11-28 (por delegação). Spec: [ajustes-do-piloto.spec.md](ajustes-do-piloto.spec.md).

## Abordagem e decisões

- D-1: A divisão pelo separador fica em `ops` (`dropBlank` vira `splitItems`), logo depois de ler
  os valores e antes da conversão de tipo; vale para `insert`, `set` e `append`, e portanto para
  CLI e MCP. A checagem "item contém o separador" do codificador continua como rede, mas não é
  mais alcançável por entrada do usuário.
- D-2: O escape de `;` no `recview` depende de `Table.IsList` da coluna. `DecodeRecview` ganha a
  função de lista opcional para continuar fazendo o caminho de volta; sem ela, trata toda coluna
  como lista (comportamento anterior).
- D-3: `nearest`/`per` ficam em `ops.Query` (arquivo `nearest.go`), aplicados depois do filtro e
  antes da ordenação; o grupo reaproveita a lógica de `groupsOf` do `aggregate` (lista concorre
  em cada item). Distância numérica em `float64`; datas em segundos.
- D-4: Parâmetros novos: `Request.Nearest string` (`Campo=valor`) e `Request.Per []string`; CLI
  `--nearest` e `--per`; MCP `nearest` e `per` na ferramenta `query`.

- D-5: Correções da revisão (2026-11-28): o resultado do `nearest` volta para a ordem do arquivo
  (saía na ordem dos grupos); a distância entre datas usa segundos Unix (`time.Sub` satura depois
  de ~292 anos e gerava empate); o help da CLI cita `-s Tags=a,b` para listas numa linha.

## Ordem de construção

1. Itens pelo separador (RN-1, RN-2).
2. Recview sem escape à toa (RN-3, RN-4).
3. `nearest`/`per` em `ops`, CLI e MCP (RN-5 a RN-7).
4. Docs, changelog, revisão e arquivamento.
