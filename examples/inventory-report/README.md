# Inventory report

A complete Act example using only Python 3's standard library. The task demonstrates JSON Schema input validation, CSV input, dynamic interactions, parallel steps, dependency outputs, logs, metadata and published JSON, CSV and HTML reports.

From the repository root, build `go build -o act ./cmd/act`.

In one terminal start the API:

```sh
./act serve -addr 127.0.0.1:8080 examples
```

In another terminal start the task:

```sh
./act run -input examples/inventory-report/sample-input examples/inventory-report
```

Copy the printed run ID into `RUN_ID` in a third terminal:

```sh
RUN_ID=YOUR_RUN_ID
BASE="http://127.0.0.1:8080/tasks/inventory-report/runs/$RUN_ID"
curl -fsS "$BASE/interactions"
```

Once the category request appears, submit a JSON array:

```sh
curl -fsS -X POST -H 'Content-Type: application/json' \
  -d '["hardware","office"]' \
  "$BASE/steps/configure-report/interactions/categories/response"
```

To observe live updates, run `curl -N "$BASE/events"` in another terminal before submitting the answer. The stream includes state, log and interaction events. The task waits until answered or cancelled.

After completion:

```sh
curl -fsS "$BASE/steps/summarize/metadata"
curl -fsS "$BASE/output"
curl -fsS "$BASE/output/generate-report/report.json"
```

The published files are also under `examples/inventory-report/runs/$RUN_ID/output/generate-report/`. Open `report.html` in a browser. With the sample input and the answer above, expect 30 total units and three low-stock items (threshold 10, exclusive).

Optional cleanup after completion: `curl -fsS -X POST "$BASE/cleanup"`. Published reports remain available.

The API is unauthenticated; keep it on localhost. No AI agent or external Python package is required.
