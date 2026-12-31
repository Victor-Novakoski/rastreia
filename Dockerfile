FROM golang:1.27-alpine AS dev
RUN go install github.com/air-verse/air@v1.68.0
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
# Compila fora de /src para não deixar arquivos de root na pasta do projeto.
CMD ["air", "-c", ".air.toml", "--tmp_dir", "/tmp/air", "--build.cmd", "go build -o /tmp/air/api ./cmd/api", "--build.bin", "/tmp/air/api"]

FROM golang:1.27-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/ ./cmd/api ./cmd/worker

# Usado só pelo estágio site.
FROM node:22-alpine AS web
WORKDIR /web
COPY web/package.json web/package-lock.json ./
RUN npm ci
COPY web .
# Endereço público do serviço: front e API ficam na mesma origem.
ARG VITE_API_URL=http://localhost:8080
ENV VITE_API_URL=$VITE_API_URL VITE_SITE_URL=$VITE_API_URL
RUN npm run build

FROM gcr.io/distroless/static-debian12:nonroot AS prod
# A mesma imagem roda a API (padrão) e o worker de notificações (entrypoint /worker).
COPY --from=build /out/api /out/worker /
EXPOSE 8080
ENTRYPOINT ["/api"]

# Front, API e worker num serviço só, para hospedagem gratuita (docs/DEPLOY.md).
# É o último estágio porque é o que o provedor constrói.
FROM prod AS site
COPY --from=web /web/dist /web
ENV WEB_DIR=/web EMBED_WORKER=true
