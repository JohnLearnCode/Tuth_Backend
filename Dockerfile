FROM golang:1.26-alpine AS build

WORKDIR /src

COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/tuth-server ./cmd/server

FROM alpine:3.21

RUN adduser -D -u 10001 app
USER app

COPY --from=build /out/tuth-server /usr/local/bin/tuth-server

EXPOSE 8080

ENTRYPOINT ["tuth-server"]
