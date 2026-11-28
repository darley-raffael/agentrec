# Fase 2 — ferramentas vs. arquivo no contexto (tamanho M, 50 registros)

## Leitura

| modelo | modo | geral | leitura direta | agregação | tokens de entrada/pergunta | US$/1000 perguntas |
|---|---|---:|---:|---:|---:|---:|
| gpt-4.1 | agentrec MCP | **100%** | 100% | 100% | 1251 | 2.91 |
| gpt-4.1 | contexto (json) | **68%** | 98% | 7% | 4158 | 3.17 |
| gpt-4.1 | contexto (recview) | **74%** | 100% | 21% | 2116 | 1.96 |
| gpt-4.1 | ferramentas (protótipo) | **100%** | 100% | 100% | 1121 | 2.61 |
| gpt-4.1-mini | agentrec MCP | **100%** | 100% | 100% | 1242 | 0.57 |
| gpt-4.1-mini | contexto (json) | **70%** | 96% | 18% | 4158 | 0.61 |
| gpt-4.1-mini | contexto (recview) | **70%** | 98% | 14% | 2116 | 0.40 |
| gpt-4.1-mini | ferramentas (protótipo) | **99%** | 98% | 100% | 1090 | 0.51 |

## Edição

| modelo | modo | geral | alterar | lista | inserir | remover | massa | arquivo inválido | erros de ferramenta | turnos | tokens de entrada/tarefa | US$/1000 tarefas |
|---|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| gpt-4.1 | file_json | **91%** | 100% | 100% | 100% | 100% | 50% | 0 | 3 | 2.7 | 12280 | 9.68 |
| gpt-4.1 | file_yaml | **83%** | 100% | 100% | 80% | 100% | 25% | 0 | 9 | 2.6 | 9188 | 7.33 |
| gpt-4.1 | mcp_edit | **100%** | 100% | 100% | 100% | 100% | 100% | 0 | 0 | 2.0 | 1866 | 4.13 |
| gpt-4.1 | tools_edit | **100%** | 100% | 100% | 100% | 100% | 100% | 0 | 0 | 2.0 | 1544 | 3.45 |
| gpt-4.1-mini | file_json | **65%** | 80% | 75% | 40% | 100% | 25% | 4 | 12 | 2.6 | 12103 | 2.78 |
| gpt-4.1-mini | file_yaml | **87%** | 100% | 75% | 100% | 100% | 50% | 0 | 8 | 2.3 | 9491 | 2.59 |
| gpt-4.1-mini | mcp_edit | **100%** | 100% | 100% | 100% | 100% | 100% | 0 | 0 | 2.0 | 1909 | 0.85 |
| gpt-4.1-mini | tools_edit | **100%** | 100% | 100% | 100% | 100% | 100% | 0 | 0 | 2.0 | 1544 | 0.69 |

Sessões da Fase 2: 520 · custo real aproximado: US$ 1.28
