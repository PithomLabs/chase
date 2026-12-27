# CHASE service image. Build with --build-arg BIN=chase-core (or a worker/agent command).
FROM golang:1.27-bookworm AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
ARG BIN=chase-core
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/chase ./cmd/${BIN}

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/chase /usr/local/bin/chase
EXPOSE 8080
USER nonroot:nonroot
ENTRYPOINT ["/usr/local/bin/chase"]
