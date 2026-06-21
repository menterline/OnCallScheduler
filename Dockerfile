FROM golang:1.22-alpine AS build

WORKDIR /src
COPY go.mod ./
COPY cmd ./cmd
COPY internal ./internal
RUN go build -o /out/oncallscheduler ./cmd/server

FROM alpine:3.20

WORKDIR /app
COPY --from=build /out/oncallscheduler ./oncallscheduler
COPY web ./web

ENV PORT=8080
EXPOSE 8080

CMD ["./oncallscheduler"]
