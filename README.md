# On-Call Scheduler

A Go and HTMX web app for generating sequential on-call schedules from doctor availability.

## Scheduling Methodology

The scheduler creates one continuous coverage window from the selected start date through the selected end date. It splits that window into back-to-back shifts using the requested number of days per shift. If the range does not divide evenly, the final shift is shortened to end exactly on the selected end date.

Doctor unavailable ranges are hard constraints. If a doctor's unavailable range overlaps any part of a shift, including the first or last day, that doctor is not eligible for that shift.

For each shift, the scheduler:

1. Finds every doctor who is available for the full shift.
2. Scores each available doctor by how many shifts they have already been assigned.
3. Tries the doctor with the lowest assignment count first.
4. Breaks deterministic ties by doctor name.
5. Backtracks to try alternate doctors if a later shift cannot be completed.

This means the primary goal is coverage without violating unavailability, and the secondary goal is an even distribution of shifts.

If a perfect schedule cannot be made, the scheduler does not assign unavailable doctors just to fill gaps. Instead, it leaves impossible shifts unassigned and returns warnings showing which date ranges need manual attention.

The search is deterministic and backtracking-based. It aims for a complete schedule first, using balance as the order in which choices are tried. If an early assignment causes a later dead end, the scheduler rewinds and tries the next available doctor for that earlier shift. It stops once it finds a complete valid schedule. If no complete schedule exists, it returns the best partial result found, prioritizing the fewest unassigned shifts and then the most even distribution.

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
