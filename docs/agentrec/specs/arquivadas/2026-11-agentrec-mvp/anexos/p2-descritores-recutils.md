# P-2: descritores desconhecidos no GNU recutils (teste em 2026-11-27)

Ambiente: GNU recutils 1.9 (Homebrew, Linux/WSL2). Arquivos de teste com um tipo `Fato`.

| Caso | Resultado |
|---|---|
| `%ttl: Expira` (descritor desconhecido) | `recfix` aceita (exit 0) |
| `%agentrec_expira: Expira` | aceito |
| `%Agentrec_expira: Expira` | aceito |
| `%agentrec-expira: Expira` (hífen) | **rejeitado**: `error: expected a record` |
| `recins` em arquivo com `%ttl` | insere o registro e **preserva** o descritor |
| Campos comuns `Ag_criado_por`, `Ag_expira`, `Ag_substitui` | aceitos |
| `%type: Ag_expira date` com `2026-12-31T23:59:00-03:00` | aceito; `recsel -e 'Ag_expira >> "2026-12-01"'` compara corretamente |
| `%type: D date` com `amanhã talvez` | rejeitado: `invalid date` |
| `%type: Ag_substitui rec Fato` apontando para chave inexistente | `recfix` **não** reclama |

## Conclusões

1. Podemos usar descritores próprios, desde que o nome tenha só letras, dígitos e `_`. O prefixo
   `%agentrec_` evita colisão com descritores que o GNU recutils venha a criar.
2. Valores (ator, datas, expiração, substituição) ficam em campos comuns: assim o GNU recutils
   também consegue consultá-los e validar seus tipos.
3. O agentrec valida mais que o GNU recutils (por exemplo, referências `rec` inexistentes). Isso
   não quebra a RN-2: todo arquivo válido para o agentrec continua válido para o GNU recutils.
4. Só a versão 1.9 foi testada; os testes de compatibilidade (CA-1, CA-2) devem rodar contra o
   `recfix` instalado no CI.
