FROM golang:1.26-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -o /out/api ./cmd/api && CGO_ENABLED=0 go build -trimpath -o /out/admin ./cmd/admin && CGO_ENABLED=0 go build -trimpath -o /out/curriculum ./cmd/curriculum
FROM alpine:3.23
RUN apk add --no-cache ca-certificates && adduser -D -u 10001 app
COPY --from=build /out/api /out/admin /out/curriculum /usr/local/bin/
USER app
EXPOSE 8080
ENTRYPOINT ["api"]
