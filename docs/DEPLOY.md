# Deploy

Como publicar o Rastreia sem custo e sem cartão: **um serviço no Render, com o banco no Neon e o RabbitMQ no CloudAMQP**. O porquê está na [decisão 099](decisoes/099-render-neon-e-cloudamqp-num-servico-so.md). Limites conferidos nas páginas oficiais em 24/12/2026; confira de novo antes de publicar.

## O que vai no ar

Uma imagem só (o último estágio do `Dockerfile`, `site`): a API serve o build do front (`WEB_DIR`) e roda o worker junto (`EMBED_WORKER`). Front e API ficam na mesma origem, o que o cookie de sessão `SameSite=Strict` exige. Sem Redis (uma instância não precisa) e sem e-mail (`EMAIL_ENABLED=false`); o Web Push funciona.

| Peça | Onde | Limite do plano grátis |
| --- | --- | --- |
| Front, API e worker | [Render](https://render.com/docs/free) | 750 h por mês; dorme com 15 min sem tráfego e acorda em cerca de 1 min |
| PostgreSQL | [Neon](https://neon.com/docs/introduction/plans) | 1 GB e 100 CU-h por mês (cerca de 400 h ligado); suspende com 5 min sem uso |
| RabbitMQ | [CloudAMQP](https://www.cloudamqp.com/plans.html), Little Lemur | 1 milhão de mensagens por mês, 20 conexões |

O que esperar:

- A primeira visita depois de um tempo parado demora cerca de 1 minuto.
- Não use um ping para manter o serviço acordado: o relay consulta o banco a cada segundo, e 24 horas por dia gastam cerca de 180 CU-h, mais que os 100 do Neon.
- O Neon fica acessível pela internet, protegido pela senha gerada e por TLS; restringir por IP é recurso pago.
- Dormindo, nada roda: retenção de dados e avisos esperam o serviço acordar, e aviso com mais de 1 hora é descartado.

## Alternativas comparadas

| Opção | Por que não |
| --- | --- |
| Front e API em dois serviços do Render | `onrender.com` está na [Public Suffix List](https://publicsuffix.org/list/): dois subdomínios são sites diferentes, e o cookie de sessão não iria. Também não há worker grátis |
| [Postgres do Render](https://render.com/docs/free) | expira em 30 dias |
| [Supabase](https://supabase.com/pricing) | pausa depois de 1 semana sem uso |
| [Aiven](https://aiven.io/docs/products/postgresql/concepts/pg-free-tier) | boa troca para o Neon se o serviço ficar sempre acordado: não conta horas. Pode ser desligado se ficar sem uso |
| [Koyeb](https://www.koyeb.com/docs/faqs/pricing), [Northflank](https://northflank.com/pricing) e [Fly.io](https://docs.fly.io/about/pricing) | pedem cartão |
| [Oracle Always Free](https://docs.oracle.com/iaas/Content/FreeTier/freetier.htm) | máquina sempre ligada, caberia a arquitetura completa, mas pede cartão, pode faltar vaga e a instância ociosa pode ser recolhida |
| [Google e2-micro](https://docs.cloud.google.com/free/docs/free-cloud-features) | pede cartão, tem 1 GB de memória e as páginas oficiais divergem sobre a cobrança do IP externo |

## Passo a passo

O `main` é o que vai ao ar: faça antes o merge da `develop` na `main`. Guarde os segredos só no painel do Render.

### 1. Banco (Neon)

1. Crie a conta e um projeto na região **AWS US East (N. Virginia)**, com o Postgres 17.
2. Em "Connect", **desligue o "Connection pooling"** e copie a URL. As migrations rodam na subida e precisam da conexão direta (host sem `-pooler`).
3. Confira que ela termina com `sslmode=require`.

### 2. RabbitMQ (CloudAMQP)

1. Crie a conta e uma instância no plano **Little Lemur**, de RabbitMQ, numa região do leste dos EUA.
2. Na página da instância, copie a "AMQP URL" e use a versão com TLS (`amqps://`).

### 3. Segredos

Gere na sua máquina e cole direto no Render, sem salvar em arquivo:

```bash
openssl rand -hex 32
```

```bash
go run ./cmd/worker vapid
```

O primeiro é o `JWT_SECRET`; o segundo, o par de chaves do Web Push.

### 4. Serviço (Render)

1. Crie um **Web Service** a partir do repositório: runtime **Docker**, branch `main`, região **Virginia**, plano **Free**. O nome define o endereço, por exemplo `https://rastreia.onrender.com`; abaixo, `<URL>` é esse endereço, sem barra no fim.
2. Em "Health Check Path", use `/health`.
3. Em "Auto-Deploy", escolha **After CI Checks Pass**.
4. Preencha as variáveis:

| Variável | Valor |
| --- | --- |
| `VITE_API_URL` | `<URL>` (entra no build do front) |
| `APP_ENV` | `production` |
| `DATABASE_URL` | a do Neon |
| `DB_MAX_CONNS` | `5` |
| `RABBITMQ_URL` | a do CloudAMQP |
| `JWT_SECRET` | o gerado no passo 3 |
| `CORS_ORIGINS` | `<URL>` |
| `TRACKING_URL` | `<URL>/rastreio` |
| `EMAIL_ENABLED` | `false` |
| `VAPID_PUBLIC_KEY`, `VAPID_PRIVATE_KEY` | as do passo 3 |
| `VAPID_SUBJECT` | `<URL>` |
| `TRUST_PROXY` | `true` |
| `CLIENT_IP_HEADER` | `CF-Connecting-IP`, a conferir no passo 5 |
| `ADMIN_EMAIL`, `ADMIN_PASSWORD` | a conta de demonstração; a senha de exemplo é recusada |

`PORT`, `WEB_DIR` e `EMBED_WORKER` já vêm prontos do Render e da imagem. O Render repassa as variáveis como argumentos do build; o `Dockerfile` só usa a `VITE_API_URL`, então nenhum segredo entra na imagem. Ao mudar a `VITE_API_URL`, publique de novo.

### 5. Conferir

1. `<URL>/health` responde `{"status":"ok"}`.
2. **IP do cliente.** O Render não documenta em que cabeçalho manda o IP do visitante. Abra `<URL>/deliveries` no computador e no celular fora do Wi-Fi e olhe no log o campo `ip`: precisam ser dois IPs diferentes, os seus. Repita pelo terminal mandando um valor falso, `curl -H "CF-Connecting-IP: 1.2.3.4" <URL>/deliveries`: o log não pode mostrar `1.2.3.4`. Se mostrar, apague a `CLIENT_IP_HEADER` e teste de novo com o `X-Forwarded-For`. Sem isso certo, o rate limit vale para todos juntos ou pode ser contornado.
3. Entre com a conta de demonstração, recarregue uma página interna (F5) e confira que a sessão continua.
4. Abra um rastreio numa aba, mude o status em outra e veja mudar sozinho. Ative o aviso e mude de novo.
5. `curl -I <URL>` mostra `Content-Security-Policy: frame-ancestors 'none'` e `Strict-Transport-Security`.

## Voltar atrás

No Render, "Rollback" no deploy anterior. As migrations não voltam sozinhas: se o deploy trouxe uma, confira se a versão anterior funciona com o esquema novo.
