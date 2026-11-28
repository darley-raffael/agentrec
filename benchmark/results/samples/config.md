# Servico

## s1
- Nome: worker-1
- Ambiente: prod
- Host: worker-1.interno.local
- Porta: 8080
- Habilitado: true
- Opcoes:
  - timeout_ms: 500
  - retries: 5

## s2
- Nome: worker-2
- Ambiente: prod
- Host: worker-2.interno.local
- Porta: 5432
- Habilitado: true
- Opcoes:
  - timeout_ms: 5000
  - retries: 0
  - pool: 5
- Tags: segurança, dados

## s3
- Nome: api-3
- Ambiente: hml
- Host: api-3.interno.local
- Porta: 9000
- Habilitado: true
- Opcoes:
  - timeout_ms: 1000
  - retries: 2
- Tags: preferência

## s4
- Nome: gateway-4
- Ambiente: prod
- Host: gateway-4.interno.local
- Porta: 5432
- Habilitado: true
- Opcoes:
  - timeout_ms: 500
  - retries: 3
- Tags: dados, segurança

## s5
- Nome: scheduler-5
- Ambiente: hml
- Host: scheduler-5.interno.local
- Porta: 8080
- Habilitado: true
- Opcoes:
  - timeout_ms: 3000
  - retries: 4
  - pool: 10
- Tags: preferência

## s6
- Nome: gateway-6
- Ambiente: hml
- Host: gateway-6.interno.local
- Porta: 8080
- Habilitado: false
- Opcoes:
  - timeout_ms: 500
  - retries: 2

## s7
- Nome: api-7
- Ambiente: prod
- Host: api-7.interno.local
- Porta: 9000
- Habilitado: true
- Opcoes:
  - timeout_ms: 5000
  - retries: 0
- Tags: decisão, produto

## s8
- Nome: scheduler-8
- Ambiente: hml
- Host: scheduler-8.interno.local
- Porta: 9000
- Habilitado: true
- Opcoes:
  - timeout_ms: 1000
  - retries: 5
  - pool: 10
- Tags: infra

## s9
- Nome: gateway-9
- Ambiente: dev
- Host: gateway-9.interno.local
- Porta: 5432
- Habilitado: true
- Opcoes:
  - timeout_ms: 500
  - retries: 4
- Tags: segurança

## s10
- Nome: api-10
- Ambiente: prod
- Host: api-10.interno.local
- Porta: 5432
- Habilitado: true
- Opcoes:
  - timeout_ms: 5000
  - retries: 2
