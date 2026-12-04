FROM golang:1.27.4-alpine AS build
WORKDIR /src
COPY go.mod *.go ./
RUN CGO_ENABLED=0 go build -trimpath -ldflags='-s -w' -o /app .

FROM alpine:3.24
RUN addgroup -S app && adduser -S -G app app && mkdir /data && chown app:app /data
USER app
COPY --from=build /app /app
ENV DATA_DIR=/data ADDR=:8080
EXPOSE 8080
VOLUME /data
CMD ["/app"]
