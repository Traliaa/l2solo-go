FROM node:24-alpine AS ui
WORKDIR /ui
COPY web/package*.json ./
RUN npm ci --no-audit
COPY web .
RUN npm run build
FROM golang:1.26-alpine AS build
WORKDIR /src
COPY go.* ./
RUN go mod download
COPY . .
COPY --from=ui /ui/dist web/dist
RUN CGO_ENABLED=0 GOAMD64=v1 go build -o /solo ./cmd/l2solo
FROM alpine:3.23
RUN apk add --no-cache ca-certificates
COPY --from=build /solo /usr/local/bin/l2solo
USER 65532:65532
ENTRYPOINT ["l2solo"]
CMD ["all"]
