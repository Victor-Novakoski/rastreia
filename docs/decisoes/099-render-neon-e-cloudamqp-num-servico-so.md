# 099. Render, Neon e CloudAMQP, com front, API e worker num serviço só

- **Data:** 2026-12-24
- **Status:** proposta

## Contexto

A [decisão 097](097-deploy-sem-custo-de-hospedagem.md) pede hospedagem gratuita. Os planos sem cartão não têm worker em segundo plano, e os subdomínios que eles dão (como `onrender.com`) contam como sites diferentes, o que impede o cookie `SameSite=Strict` entre front e API separados.

## Decisão

Um serviço no Render com front, API e worker no mesmo processo e na mesma origem; PostgreSQL no Neon; RabbitMQ no CloudAMQP; sem Redis e sem envio de e-mail. Tudo liga por variável (`WEB_DIR`, `EMBED_WORKER`, `EMAIL_ENABLED`), e em desenvolvimento a arquitetura continua com as peças separadas.

Alternativas descartadas: a comparação está em [DEPLOY.md](../DEPLOY.md#alternativas-comparadas).

## Consequência

O serviço dorme sem tráfego e a primeira visita demora cerca de 1 minuto. O worker para junto com a API. O banco fica acessível pela internet, protegido por senha forte e TLS, e não numa rede privada como a decisão 097 pedia. Para voltar a separar, basta não definir as variáveis e usar o estágio `prod` da imagem.
