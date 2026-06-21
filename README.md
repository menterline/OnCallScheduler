# On-Call Scheduler

A Go and HTMX web app for generating sequential on-call schedules from doctor availability.

## Local Run

```sh
go run ./cmd/server
```

Open `http://localhost:8080/index`.

The app also exposes:

- `GET /` redirects to `/index`
- `GET /healthz` returns `ok`

## Docker

```sh
docker build -t oncallscheduler .
docker run --rm -p 8080:8080 oncallscheduler
```

The server reads `PORT`, defaulting to `8080`, which works for Azure App Service for Containers or Azure Container Apps.
