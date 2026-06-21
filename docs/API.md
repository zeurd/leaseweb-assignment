# API Reference

Base URL in local development: `http://localhost:8080`

All responses are JSON. Successful import and filter-option responses use a
`data` envelope. Server-list responses return `data` plus `pagination`.

## Demonstration UI

`GET /` serves a small catalogue UI from the same Go binary. It uses the API
endpoints documented below, starts with the bundled CSV when the server is run
from the repository, and supports a replacement CSV import from the browser.

The UI is static HTML, CSS, and JavaScript: it adds no framework bundle or
separate frontend service.

## Import Servers

`POST /api/v1/servers/import`

Query parameters:

| Name | Default | Values |
| --- | --- | --- |
| `mode` | `replace` | `replace`, `append` |

Raw CSV:

```bash
curl -X POST "http://localhost:8080/api/v1/servers/import?mode=replace" \
  -H "Content-Type: text/csv" \
  --data-binary @servers_filters_assignment.csv
```

Multipart CSV:

```bash
curl -X POST "http://localhost:8080/api/v1/servers/import" \
  -F "file=@servers_filters_assignment.csv"
```

Response:

```json
{
  "data": {
    "mode": "replace",
    "imported": 486,
    "skipped": 0
  }
}
```

Rows that cannot be parsed are skipped and reported. If no rows are valid, the
response is `400` and the parse summary is returned under `error.details`.

## List Servers

`GET /api/v1/servers`

Query parameters:

| Name | Example | Description |
| --- | --- | --- |
| `storage_min` | `1TB` | Inclusive lower bound on total storage |
| `storage_max` | `4TB` | Inclusive upper bound on total storage |
| `ram` | `16GB,32GB` | One or more RAM sizes |
| `hdd_type` | `SSD` | `SAS`, `SATA`, or `SSD` |
| `location` | `DAL-10` | Location code or city |
| `page` | `1` | 1-based page number |
| `page_size` | `50` | Page size, capped at 200 |
| `sort` | `price` | `id` (default), `price`, or `storage` |
| `order` | `desc` | `asc` (default) or `desc` |

Example:

```bash
curl "http://localhost:8080/api/v1/servers?storage_min=1TB&storage_max=4TB&ram=16GB,32GB&hdd_type=SATA&location=AMS-01"
```

`price` sort compares the source numeric amount without converting between EUR,
USD, and SGD. The response always retains the original currency and raw source
price so clients can present it accurately.

Response:

```json
{
  "data": [
    {
      "id": 1,
      "model": "Dell R210Intel Xeon X3440",
      "ram": { "size_gb": 16, "type": "DDR3", "raw": "16GBDDR3" },
      "storage": {
        "disk_count": 2,
        "disk_size_gb": 2000,
        "total_gb": 4000,
        "type": "SATA",
        "raw": "2x2TBSATA2"
      },
      "location": { "city": "Amsterdam", "code": "AMS-01", "raw": "AmsterdamAMS-01" },
      "price": { "amount": "49.99", "cents": 4999, "currency": "EUR", "raw": "\u20ac49.99" }
    }
  ],
  "pagination": {
    "page": 1,
    "page_size": 50,
    "total": 1,
    "total_pages": 1
  }
}
```

## Filter Options

`GET /api/v1/servers/filters`

Response:

```json
{
  "data": {
    "storage_gb": [0, 250, 500, 1000, 2000, 3000, 4000, 8000, 12000, 24000, 48000, 72000],
    "ram_gb": [2, 4, 8, 12, 16, 24, 32, 48, 64, 96, 128],
    "hdd_types": ["SAS", "SATA", "SSD"],
    "locations": [
      { "code": "AMS-01", "city": "Amsterdam", "count": 105 }
    ]
  }
}
```

`storage_gb` and `ram_gb` follow the assignment's specified filter values.
128GB is added to `ram_gb` because it exists in the supplied dataset. Locations
are derived from the imported catalogue.

## Errors

```json
{
  "error": {
    "code": "invalid_input",
    "message": "invalid input: hdd_type must be one of SAS, SATA, SSD"
  }
}
```

Common statuses:

| Status | Code | Meaning |
| --- | --- | --- |
| `400` | `invalid_input` | Bad query, bad import mode, or no valid CSV rows |
| `405` | `method_not_allowed` | Wrong HTTP method |
| `413` | `payload_too_large` | CSV exceeds upload limit |
| `500` | `internal_error` | Unexpected server error |
| `404` | `not_found` | Unknown API endpoint |
