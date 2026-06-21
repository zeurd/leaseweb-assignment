# Dedicated Servers API

A small Go REST API and demonstration UI for the Leaseweb assignment: import
the server CSV, display the imported servers, and filter them by storage, RAM,
disk type, and location.

This version is intentionally modest. It uses the Go standard library and an
in-memory catalogue. For a 486-row assignment dataset, a database and cache add
operational weight without proving much more about the core problem.

## Requirements

- Go 1.26+

### Source Format Assumption

The interview brief refers to `servers_filters_assignment.xlsx`. For a simple,
portable import flow, that workbook was exported without transformation to the
version-controlled [`servers_filters_assignment.csv`](servers_filters_assignment.csv)
used by this project. The import endpoint intentionally accepts CSV, which keeps
the sample data inspectable and makes browser and command-line imports trivial.

## Quick Start

```bash
make check
make demo
```

`make check` runs unit tests, race tests, `go vet`, and a build. `make demo`
starts the API and UI after those checks pass. Open
[`http://localhost:8080`](http://localhost:8080) after starting the server.
The bundled CSV is loaded automatically so the demonstration is ready
immediately.

To start with an empty catalogue and demonstrate importing the CSV from the UI,
use:

```bash
make run
```

The empty UI still exposes the specified storage, RAM, and disk-type controls.
Choose **Import CSV** in the header and select
`servers_filters_assignment.csv`; the catalogue, locations, and table refresh
without restarting the server.

Set `PORT` to use another port:

```bash
PORT=9090 go run ./cmd/server
```

`make run` is equivalent to `SEED_CSV=- go run ./cmd/server`. `make demo` keeps
the automatic seed so the interviewer can explore the catalogue immediately.

Import the bundled CSV:

```bash
curl -X POST http://localhost:8080/api/v1/servers/import \
  -H "Content-Type: text/csv" \
  --data-binary @servers_filters_assignment.csv
```

Then list servers:

```bash
curl "http://localhost:8080/api/v1/servers?page_size=5"
```

## Endpoints

Base path: `/api/v1`

| Method | Path | Purpose |
| --- | --- | --- |
| `POST` | `/servers/import` | Import raw CSV or multipart field `file` |
| `GET` | `/servers` | List imported servers with filters and pagination |
| `GET` | `/servers/filters` | Return filter values for UI controls |
| `GET` | `/healthz` | Basic liveness check |
| `GET` | `/` | Demonstration catalogue UI |

See [docs/API.md](docs/API.md) for request and response examples.

## Filters

`GET /api/v1/servers` supports:

| Query parameter | Example | Notes |
| --- | --- | --- |
| `storage_min` | `1TB`, `250GB`, `1000` | Inclusive lower bound on total storage in GB |
| `storage_max` | `4TB` | Inclusive upper bound on total storage in GB |
| `ram` | `ram=16GB,32GB&ram=64` | Repeatable or comma-separated |
| `hdd_type` | `SAS`, `SATA`, `SSD` | Case-insensitive input accepted |
| `location` | `DAL-10`, `Dallas` | Repeatable or comma-separated |
| `page` | `2` | 1-based, default `1` |
| `page_size` | `50` | Default `50`, max `200` |

Filter option values are exposed at `/api/v1/servers/filters`. Storage and RAM
follow the assignment's specified UI values; locations are derived from the
current CSV.

### Filter Value Assumption

The prompt lists fixed RAM and storage values, and the UI preserves those values
exactly. The supplied data also contains 128GB RAM servers, so 128GB is added as
one documented RAM checkbox to keep that inventory filterable. Some specified
values have no matching server in this dataset, such as 2GB/12GB/24GB/48GB RAM
and 48TB/72TB storage, but remain available because they are part of the stated
filter contract.

## Design Notes

What this branch includes:

- Standard-library HTTP server.
- Embedded HTML, CSS, and JavaScript UI with no frontend framework or build
  pipeline.
- In-memory catalogue guarded by a mutex.
- CSV parser for the packed source fields, e.g. `2x2TBSATA2`,
  `San FranciscoSFO-12`, and `S$565.99`.
- Replace and append import modes.
- Server-side sorting by import order, price, or storage.
- Tests for the parser, catalogue behavior, HTTP handlers, validation, and the
  real bundled CSV.

### Storage Boundary

`Catalog` depends on the small `Store` interface, with `MemoryStore` as the
default implementation. This keeps the present solution proportional to the
assignment while making a persistence upgrade contained:

1. Implement `PostgresStore` with `Replace`, `Append`, `List`, and `Options`.
2. Store the existing normalized fields (`storage_gb`, `ram_size_gb`,
   `hdd_type`, and `location_code`) as columns.
3. Translate `Filter` into parameterized SQL and add indexes to those filter
   columns when catalogue size warrants them.
4. Change the application wiring from `NewMemoryStore()` to
   `NewPostgresStore(...)`; the parser, API handlers, and UI do not change.

The code comments on `Store` and `MemoryStore` describe that contract beside
the implementation.

### UI and Performance

The UI is intentionally an operational catalogue, not a marketing page. It
loads filters and inventory from the API, imports a replacement CSV, and keeps
the table paginated. Rendering stays small and predictable by using no external
dependencies, a maximum page size of 100 in the UI, `DocumentFragment` row
insertion, debounced storage sliders, and abortable fetches so rapid filter
changes cannot render stale results. CSS and JavaScript assets are served from
the Go binary and cache for one hour; the HTML shell revalidates on each visit.

What this branch deliberately leaves out:

- PostgreSQL and migrations. The assignment does not require persistence, joins,
  or multi-instance deployment.
- Read cache. Filtering a few hundred in-memory rows is already cheap, and cache
  invalidation would add complexity.
- Docker and production config. A single `go run` is easier to review for this
  scope.

If this were becoming a real production service, persistence would be the first
thing to add. Until then, the simpler version keeps attention on the assignment.

Prices are displayed exactly as supplied by the CSV. The source mixes EUR, USD,
and SGD, so price sorting compares the unconverted numeric source amounts; it
does not imply a cross-currency value comparison.
