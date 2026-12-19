FROM golang:1.25-alpine AS build
WORKDIR /src
COPY go.mod *.go ./
FROM build AS test
RUN go test -v ./...
FROM build AS compile
RUN CGO_ENABLED=0 go build -trimpath -ldflags='-s -w' -o /clima .
FROM alpine:3.22
RUN apk add --no-cache ca-certificates
COPY --from=compile /clima /usr/local/bin/clima
USER 65534:65534
ENV PORT=8080
EXPOSE 8080
ENTRYPOINT ["/usr/local/bin/clima"]
