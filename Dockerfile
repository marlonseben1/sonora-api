FROM golang:1.27-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/api ./cmd/api
# A imagem final não tem shell para criar a pasta das capas; ela nasce aqui e o COPY abaixo
# passa o dono para o usuário nonroot (65532).
RUN mkdir -p /out/dados/capas

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/api /api
COPY --from=build --chown=65532:65532 /out/dados /dados
# Monte o volume das capas aqui.
ENV CAPAS_DIR=/dados/capas
EXPOSE 8080
HEALTHCHECK --interval=30s --timeout=5s --start-period=10s --retries=3 CMD ["/api", "health"]
ENTRYPOINT ["/api"]
