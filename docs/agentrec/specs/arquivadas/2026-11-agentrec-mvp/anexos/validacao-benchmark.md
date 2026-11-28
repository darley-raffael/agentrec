# Validação das hipóteses (benchmark, 2026-11-27)

Fonte: `benchmark/` (Python + uv). Relatórios completos em `benchmark/results/phase0.md`,
`phase1_M.md` e `phase2.md`. Dados sintéticos em 5 casos de uso (memória, tarefas, glossário,
saída estruturada, configuração); modelos gpt-4.1 e gpt-4.1-mini.

| Hipótese | Resultado | Evidência principal |
|---|---|---|
| H1 – tokens | ✅ | Visão compacta (`recview`) usa 52% menos tokens que JSON e cerca de 35% menos que YAML e TOON 4.4; empata com CSV. O armazenamento (`rec`) usa 30% menos que JSON. |
| H2 – leitura | ✅ | Com os dados no contexto, `rec` e `recview` acertam tanto quanto JSON (68–74%). Leitura direta fica perto de 100% em qualquer formato. |
| H3 – ferramentas | ✅ | Ferramentas (`query`/`count`/`insert`/`update`/`delete`) acertaram 100% na leitura e na edição, contra 7–21% em contagens e filtros e 65–91% em edições com o arquivo no contexto; usaram 6–8 vezes menos tokens nas edições. |
| H4 – diffs | ➖ | `rec` empata com YAML no tamanho de diff e fica abaixo de JSON. |

## Lições que viram requisito

- Contagem, filtro e campos ausentes **não** devem depender do modelo ler o arquivo, porque falham em qualquer formato. Viram as operações `count` e `query`.
- Editar o arquivo diretamente falha em alterações que afetam vários registros (25–50% de acerto) e corrompeu JSON 4 vezes em 23 tarefas com o gpt-4.1-mini. Daí a regra de que o agente escreve só por ferramentas.
- Uma API de ferramentas ambígua gera erro. No protótipo, aceitar `set` e `append` no mesmo campo derrubou o acerto em listas; recusar a combinação com uma mensagem clara resolveu. As ferramentas devem recusar operações ambíguas e explicar como corrigi-las.
- Informar o esquema (campos, tipos, obrigatoriedade e valores permitidos) no início da sessão bastou para o modelo montar filtros corretos sem ler os dados.

## Limitações

Amostras pequenas (4 a 5 tarefas por tipo de edição), dados limpos e pedidos explícitos.
Entre duas rodadas idênticas houve variação de 5 a 20 pontos em algumas células. A robustez
(bases maiores, pedidos ambíguos, outros modelos) será medida contra o produto real, usando o
benchmark como bateria de testes.
