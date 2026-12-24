# 051. Worker sem acesso ao banco; a mensagem leva nome e e-mail

- **Data:** 2026-10-02
- **Status:** [substituída em parte por 056](056-worker-do-push-le-o-banco.md)

## Contexto

Menos permissão no worker.

## Decisão

Worker sem acesso ao banco; a mensagem leva nome e e-mail.

Alternativas descartadas: worker buscando a entrega pelo id.

## Consequência

Vale para o e-mail; o push passou a ler o banco ([056](056-worker-do-push-le-o-banco.md)).
