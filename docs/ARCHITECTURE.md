# Arquitetura

Visão geral de como o Rastreia é organizado. O porquê de cada escolha está em [decisoes/](decisoes/); as regras e armadilhas de cada parte ficam no `CLAUDE.md` da pasta dela.

## Peças

```
navegador (React + TypeScript, PWA)
   │ HTTP/JSON              │ WebSocket
   ▼                        ▼
API Go (cmd/api) ◄── pub/sub, rate limit e bloqueio de login ──► Redis
   │        │
   │        └─ relay do outbox (a cada 1 s) ──► RabbitMQ ──► worker (cmd/worker) ──► e-mail (SMTP)
   │                                                            │       └────────► Web Push
   ▼                                                            │
PostgreSQL ◄────────────── inscrições de push ──────────────────┘
```

Dois binários Go saem da mesma imagem Docker. `cmd/api` serve a API REST em JSON e os WebSockets, aplica as migrations ao subir e roda duas tarefas em segundo plano: o relay do outbox e a retenção de dados. `cmd/worker` consome as filas do RabbitMQ e manda o e-mail e o Web Push.

Na API, Redis e RabbitMQ são opcionais. Sem `REDIS_URL`, o tempo real, o rate limit e o bloqueio de login ficam em memória, o que serve para uma instância só. Sem `RABBITMQ_URL`, o relay não roda e os eventos ficam guardados no banco.

O front é uma aplicação estática (Vite) que chama a API direto pela `VITE_API_URL`.

## Camadas

Cada domínio (`user`, `delivery`, `route`, ...) segue o mesmo desenho:

```
handler  ──►  service  ──►  Store (interface)  ──►  store (sqlc)  ──►  PostgreSQL
 HTTP         regras         o que o service        queries geradas
 decode       validação      precisa do banco
 status       normalização
```

O handler só traduz HTTP, o service aplica as regras e devolve tipos do domínio, e todo acesso ao banco passa pelo código gerado pelo sqlc, sempre com parâmetros.

## Várias transportadoras

Cada transportadora é um tenant. Usuários e entregas têm `carrier_id`, que vem sempre do token, nunca do corpo da requisição. O que é de outra transportadora responde 404. O motorista só alcança as entregas atribuídas a ele, e quem recebe a entrega não tem conta: acompanha pelo código de rastreio.

## Notificações

```
API: troca de status ─┬─► delivery_events (mesma transação, published_at NULL)
                      │
relay (goroutine da API, a cada 1 s)
  └─► lê eventos não publicados (FOR UPDATE SKIP LOCKED)
      └─► exchange rastreia.events (topic, delivery.status_changed)
          ├─► fila notifications.email ──► worker ──► SMTP
          └─► fila notifications.push  ──► worker ──► serviço de push do navegador (Web Push)

em cada fila, se o envio falha:
  <fila>.retry   espera 30 s e devolve para a fila
  <fila>.dead    depois de 5 tentativas, ou na hora para mensagem inválida
```

`delivery_events` é ao mesmo tempo o histórico do rastreio e o outbox: a troca de status e o aviso pendente são gravados juntos, e uma queda do RabbitMQ, do worker ou da API não perde o aviso. De propósito, aviso com mais de 1 hora é descartado, no relay e no worker ([decisão 088](decisoes/088-aviso-com-mais-de-1-hora-e.md)); e o envio que falha 5 vezes vai para a fila de falhas. A entrega é pelo menos uma vez.

## Banco de dados

PostgreSQL, com o esquema nas migrations de [internal/database/migrations](../internal/database/migrations/).

| Tabela | O que guarda |
| --- | --- |
| `carriers` | as transportadoras (tenants) |
| `users` | responsáveis e motoristas, com o papel e a transportadora |
| `deliveries` | destinatário, endereço, status, motorista e código de rastreio |
| `delivery_events` | histórico de status e outbox das notificações |
| `idempotency_keys` | chaves que evitam criar a mesma entrega duas vezes |
| `refresh_tokens` | hash dos tokens de sessão, por família |
| `push_subscriptions` | navegadores que pediram aviso de uma entrega |
| `routes` | a rota de um motorista em um dia |
| `route_items` | os pacotes da rota, na ordem |

## Pastas

```
cmd/api, cmd/worker   pontos de entrada
api/                  especificação OpenAPI (servida em /openapi.yaml)
internal/             back-end em Go, um pacote por domínio
web/                  front-end (Vite, React, TypeScript, Tailwind)
docs/                 esta documentação
```

## Deploy

Sem custo de hospedagem ([decisão 097](decisoes/097-deploy-sem-custo-de-hospedagem.md)). As peças podem ir separadas (estágio `prod` da imagem, com `/api` e `/worker`) ou num serviço só (estágio `site`): com `WEB_DIR` a API serve o build do front na mesma origem, e com `EMBED_WORKER` roda o worker no mesmo processo. O plano escolhido e o passo a passo estão em [DEPLOY.md](DEPLOY.md).
