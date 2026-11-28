FROM golang:alpine AS builder
WORKDIR /usr/src
ENV GOPRIVATE=github.com/BingyanStudio/*
RUN apk update && apk add --no-cache git
# pre-copy/cache go.mod for pre-downloading dependencies and only redownloading them in subsequent builds if they change
COPY go.mod go.sum ./
RUN --mount=type=secret,id=gh_token \
    git config --global url."https://$(cat /run/secrets/gh_token):x-oauth-basic@github.com/".insteadOf "https://github.com/" \
    && go mod download && go mod verify
COPY .. .
RUN go build -o app ./cmd/main.go

FROM alpine:latest
RUN mkdir /env RUN  \
	&& apk add tzdata  \
	&& cp /usr/share/zoneinfo/Asia/Shanghai /etc/localtime \
	&& echo "Asia/Shanghai" > /etc/timezone \
	&& apk del tzdata
COPY --from=builder /usr/src/app /app
WORKDIR /env
ENTRYPOINT ["/app"]