# capcheck — capacity reconciliation tool

`capcheck` is a command-line tool that helps an OEM reconcile its power-battery
and key-component suppliers' quarterly commitments against the production plan.
It reads each supplier's submission file (committed capacity, delivery cycle,
region, key raw-material quotas and delivery windows) and a JSON configuration
(demand forecast, material quota limits, delivery tolerance, supplier aliases),
then performs three batch checks:

1. **Capacity coverage** — does the sum of supplier capacity commitments cover
   the quarterly production demand? Lists any gap per quarter.
2. **Raw-material quota duplication** — is the same key material's quota
   over-occupied across suppliers (total claimed exceeds the configured limit)?
3. **Delivery timing** — does any delivery window end after the corresponding
   model's production node plus the delivery tolerance?

The tool is deterministic (repeated runs produce identical output) and
fault-tolerant: a single missing supplier file is skipped and flagged rather
than aborting the run; supplying it and re-running fully recovers.

## Project layout

```
cmd/capcheck/        CLI entry point (subcommands: check, validate, version)
internal/config/     config loading, validation, alias + path resolution
internal/model/      shared domain types and supplier alias resolution
internal/input/      concurrent supplier-file reader, CSV parser, data-quality checks
internal/reconcile/  the three reconciliation checks and orchestrator
internal/report/     deterministic JSON report, stdout summary, exit-code mapping
examples/            sample config and supplier CSV files
```

## Build

Requires Go 1.26.

```sh
go build -o capcheck ./cmd/capcheck
```

## Usage

```sh
capcheck check --config examples/config.json
capcheck validate --config examples/config.json
capcheck version
capcheck --help
```

`check` writes a JSON report (path from `--out`, the config `output_path`, or
`capcheck-report.json` by default) and prints a summary to stdout.

`validate` loads the config and parses the supplier files, reporting any
data-quality issues without running the reconciliation checks.

## Configuration file (JSON)

| Field                   | Description                                                        |
|-------------------------|--------------------------------------------------------------------|
| `supplier_files`        | List of supplier CSV file paths (relative to the config file).    |
| `demand_forecast`      | Per-quarter/model demand and `production_start` (YYYY-MM-DD).     |
| `material_quota_limits`| Map of material name -> max total quota across suppliers.         |
| `delivery_tolerance_days` | Grace days a delivery window may end after production_start.   |
| `supplier_aliases`     | Map of canonical supplier name -> accepted alias list.            |
| `output_path`          | Optional default path for the JSON report.                        |

## Supplier file format (CSV)

The first row is a header (case-insensitive):

```
supplier,quarter,committed_capacity,delivery_lead_days,region,material,material_quota,delivery_window_start,delivery_window_end,vehicle_model
```

- `quarter` must match `YYYYQ[1-4]` (case-insensitive, normalized to uppercase).
- `committed_capacity` is the supplier's total quarterly capacity; it repeats
  across the supplier's rows and is deduplicated per `(supplier, quarter)`.
- `material`/`material_quota` and the delivery window fields are optional. A
  delivery window end can be derived from `delivery_window_start` plus
  `delivery_lead_days` when no explicit end is supplied.

See `examples/suppliers/*.csv` for a complete sample.

## Exit codes

| Code | Meaning                                |
|------|----------------------------------------|
| 0    | Normal — all checks passed.           |
| 1    | A capacity gap exists.                 |
| 2    | A quota or delivery conflict exists.   |
| 3    | Input missing or format error (config).|

Precedence is `3 > 1 > 2 > 0`. Data-quality issues (empty files, duplicate
rows, negative capacity, supplier name alias inconsistencies, malformed rows)
are always reported but do not by themselves change the exit code; a missing
supplier file is skipped and listed rather than treated as a fatal error.

## Output

- **stdout**: a human-readable summary (counts, gaps, conflicts, late
  deliveries, data-quality issues, skipped files, exit code).
- **JSON report**: `capacity_gaps`, `material_conflicts`, `late_deliveries`,
  `skipped_files`, `data_quality_issues`, and a `summary` block. The document
  is sorted and contains no timestamps, so identical inputs yield identical
  output.

## Testing

```sh
go test -timeout=120s -count=1 ./...
```

Tests cover the normal path, error paths, state transitions (skip-and-recover
for a missing supplier file), cancellation of the concurrent file reader,
idempotency and failure recovery — with no external services.

## Docker

The Dockerfile uses a pinned `golang:1.26-bookworm` build image and a distroless
runtime image containing only the binary. It supports cross-building for
`amd64` and `arm64`.

```sh
docker build -t capcheck:latest .
docker run --rm -v "$(pwd)/examples:/data" capcheck:latest check --config /data/config.json
```

Multi-arch build (requires buildx):

```sh
docker buildx build --platform linux/amd64,linux/arm64 -t capcheck:latest --load .
```

Because the runtime image has no shell, pass the subcommand and flags directly
after the image name; the config and supplier files are supplied via a volume
mount.
