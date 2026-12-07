# act

[![Go Reference](https://pkg.go.dev/badge/github.com/webermarci/act.svg)](https://pkg.go.dev/github.com/webermarci/act)
[![Test](https://github.com/webermarci/act/actions/workflows/test.yml/badge.svg)](https://github.com/webermarci/act/actions/workflows/test.yml)
[![License](https://img.shields.io/badge/License-MIT-blue.svg)](https://opensource.org/licenses/MIT)

**act** is a small workflow library and CLI for Go. Define shell steps and
their dependencies in YAML, then run them from your terminal, a Go application,
or the HTTP API.

A task is a directory containing a definition and its scripts and schemas. Each
run gets a copy of the definition and inputs, along with its own state, logs,
and published files.

## Features

- **Shell workflows** — Run independent steps in parallel and pass files between dependent steps.
- **Run snapshots** — Prepare a run now and execute it later with the same definition and inputs.
- **Run lifecycle** — Execute, cancel, fail, clean up, and delete runs through the Go or HTTP API.
- **JSON Schema validation** — Validate run inputs and answers to requests made by running steps.
- **Published outputs** — Choose which steps publish files and keep those files when you clean up intermediates.
- **Live updates** — Watch state changes, logs, and interactions from Go or over Server-Sent Events.
- **Embeddable HTTP handler** — Manage and inspect runs through a standard `http.Handler`.

## Quick start

Create `tasks/hello/definition/act.yml` with two steps. The first reads a
name from the run's inputs and writes a greeting. The second reads the greeting
through the `write` dependency and publishes it.

```yaml
name: Hello
steps:
  write:
    exec: |
      name=$(cat input/task/name.txt)
      printf 'Hello, %s\n' "$name" > output/message.txt
  publish:
    depends_on: [write]
    exec: cat input/write/message.txt > output/result.txt
output: [publish]
```

Create the input file and pass its directory to `act run`. The CLI prints the
run ID, which identifies the directory containing the result.

```sh
mkdir -p inputs
printf '%s\n' Ada > inputs/name.txt
RUN_ID=$(./act run -input ./inputs ./tasks/hello)
cat "./tasks/hello/runs/$RUN_ID/output/publish/result.txt"
# Hello, Ada
```

The [inventory report example](examples/inventory-report/README.md) shows a
larger workflow with CSV inputs, parallel steps, an interactive request, and
published JSON, CSV, and HTML reports.

## Tasks and runs

Put scripts and schemas alongside `definition/act.yml`. Under
`runs/<run-id>/`, Act stores the snapshots in `definition/` and `input/`,
the step directories in `steps/`, and the current run state in `state.json`.
Each step runs from its own directory.

| Path                  | Purpose                                                  |
| --------------------- | -------------------------------------------------------- |
| `task/`               | Link to the saved definition and its scripts and schemas |
| `input/task/`         | Link to the run's input directory                        |
| `input/<dependency>/` | Link to a dependency's step output                       |
| `output/`             | Directory for files produced by this step                |
| `run.log`             | Combined standard output and standard error              |

A failed dependency causes its dependents to be skipped. The top-level
`output` list selects the steps whose regular files are copied to
`runs/<run-id>/output/<step>/`. Omitting `output` selects all steps.
Publication skips symlinks.

The optional `input` field in `act.yml` names a JSON Schema relative to the
definition directory. When it is set, preparing a run requires a valid
`input.json` in the supplied directory.

To execute an already prepared, queued run, pass its run directory to
`act run`. Act uses the saved definition and inputs even if that directory
is mounted at a different path in a sandbox.

## Go API

Use `LoadTask` to open the task from the quick start, `CreateRun` to save a
queued run with files from `./inputs`, and `Execute` to run it.

```go
package main

import (
	"context"
	"log"

	"github.com/webermarci/act"
)

func main() {
	task, err := act.LoadTask("./tasks/hello")
	if err != nil {
		log.Fatal(err)
	}

	run, err := task.CreateRun("./inputs")
	if err != nil {
		log.Fatal(err)
	}

	if err := run.Execute(context.Background()); err != nil {
		log.Fatal(err)
	}
}
```

`Execute` blocks until the run finishes. Cancel its context to stop the run and
its active steps. Use `act.LoadRun(dir)` to open a prepared or completed run
directly. `Task.LoadRunState(id)` reads saved state without loading the
definition.

Use `Run.ListStepStates()` to inspect steps and `Run.OpenStepLog(step)` to read
a log. The caller closes the log file. `Run.StepMetadata(step)` reads the
optional `steps/<step>/metadata.json`, and `Run.ReadResponse(step, id)` reads
a saved answer. Both return raw JSON and report missing files as not found.

### Run lifecycle

A newly prepared run has the `queued` status. Execution changes it to
`running` and eventually to a terminal status.

| Status      | Meaning                                   |
| ----------- | ----------------------------------------- |
| `queued`    | Prepared but not yet executing            |
| `running`   | Execution has started                     |
| `succeeded` | Execution completed successfully          |
| `failed`    | Execution failed or was externally failed |
| `cancelled` | Execution was cancelled or prevented      |
| `skipped`   | A step was not executed                   |

Use `Status.IsTerminal()` to check whether a status is terminal.
The terminal statuses are `succeeded`, `failed`, `cancelled`, and `skipped`.

| Method         | Purpose                                       |
| -------------- | --------------------------------------------- |
| `Execute(ctx)` | Execute a queued run                          |
| `Cancel()`     | Cancel a queued run without executing it      |
| `Fail(cause)`  | Mark a queued or interrupted run as failed    |
| `Cleanup()`    | Remove intermediate files from a terminal run |
| `Delete()`     | Remove a terminal run                         |

#### Cancellation

Use `Run.Cancel()` to cancel a prepared run before execution starts.
The run and its queued steps become `cancelled`, their finish times are
recorded, and their start times remain unset. No commands are executed.

To cancel an active execution, cancel the context passed to `Execute`
instead.

`Cancel()` returns `ErrInvalidState` if the run is not queued, or
`ErrRunLocked` if another operation holds the run lock.

#### External failures

Use `Run.Fail(cause error)` to mark a queued or interrupted run as failed
without executing it.

This is useful when an external execution environment cannot be initialized
or when an application needs to finalize a run after an interrupted execution.

The run becomes `failed`, and the supplied error message is saved in its
state. Running steps become `failed`, queued steps become `skipped`, and
terminal steps remain unchanged. Existing start times are preserved.

The cause must not be nil. A nil cause returns `ErrNilCause`.
The returned error describes whether the state transition succeeded, not
the original cause of the run failure.

`Fail()` returns `ErrInvalidState` for terminal runs and `ErrRunLocked`
when another operation holds the run lock.

Act does not automatically recover, retry, or reschedule interrupted runs.
These policies belong to the application managing the executions.
`Fail()` updates saved state; it does not terminate external processes.

#### State consistency

Execution and lifecycle mutations use a per-run filesystem lock to prevent
concurrent modifications.

Individual state files are persisted separately. Lifecycle transitions
involving multiple files are not transactional. If cancellation or failure
is only partially persisted, the operation can be retried while the run
remains in an eligible state.

## Dynamic interactions

A running step can write `interactions/<id>/request.json` to ask for a JSON
value. Use letters, digits, underscores, and hyphens in the ID. Write the
request to a temporary file, rename it into place atomically, and leave the
published request unchanged.

```json
{
  "title": "Enter a scale",
  "description": "Drawing scale",
  "schema": { "type": "number", "minimum": 0.01 }
}
```

Use `Run.ListInteractions()` to find requests and `Run.Respond(step, id, answer)`
to submit an answer. Act validates it against the request schema and
atomically writes the raw JSON value to `interactions/<id>/response.json`.
The script waits for that file while the step remains running. Interaction
schemas cannot load external resources. Use run inputs for file uploads.

Steps and clients cooperate through these files. Run trusted tasks with a
trusted client or provide process isolation externally. The
[interactive shell fixture](testdata/interactive/definition/act.yml) shows
the request and response loop.

## HTTP API

Serve a directory whose direct subdirectories are tasks. Task IDs match their
directory names.

```sh
./act serve -addr 127.0.0.1:8080 ./tasks
```

Keep the service on a trusted network or put it behind an authenticated
backend. The handler executes shell commands from the task definitions and
has no built-in authentication or sandbox management.

To embed the API, use `act.NewHTTPHandler(root)` or
`act.NewHTTPHandlerWithInputLimit(root, bytes)`. The default input body limit
is 128 MiB. Call `handler.Shutdown(ctx)` alongside `http.Server.Shutdown(ctx)`
to cancel and wait for runs started by the handler. `act serve` calls both on
shutdown.

### Endpoints

| Method and path                   | Purpose                                                    |
| --------------------------------- | ---------------------------------------------------------- |
| `GET /tasks`                      | List tasks                                                 |
| `GET /tasks/{task}`               | Inspect a task                                             |
| `GET /tasks/{task}/schema`        | Read the task's input schema                               |
| `GET /tasks/{task}/runs`          | List runs                                                  |
| `POST /tasks/{task}/runs`         | Prepare a queued run with optional JSON or multipart input |
| `GET /tasks/{task}/runs/{run}`    | Read saved run state                                       |
| `DELETE /tasks/{task}/runs/{run}` | Delete a terminal run                                      |

Append these paths to `/tasks/{task}/runs/{run}` to work with a specific run.

| Method and path                                 | Purpose                                                       |
| ----------------------------------------------- | ------------------------------------------------------------- |
| `POST /execute`                                 | Start a queued run asynchronously                             |
| `POST /cancel`                                  | Cancel a queued run or a run started by this handler          |
| `POST /fail`                                    | Mark a queued or interrupted run as failed                    |
| `GET /events`                                   | Stream run events over SSE                                    |
| `GET /steps`                                    | List step states                                              |
| `GET /steps/{step}`                             | Read step state                                               |
| `GET /steps/{step}/logs`                        | Read a step log                                               |
| `GET /steps/{step}/metadata`                    | Read metadata written by a step                               |
| `GET /interactions`                             | List interaction requests and whether they have been answered |
| `GET /steps/{step}/interactions/{id}/response`  | Read a saved answer                                           |
| `POST /steps/{step}/interactions/{id}/response` | Submit a JSON answer                                          |
| `GET /output`                                   | List published files                                          |
| `GET /output/{path...}`                         | Download a published file                                     |
| `POST /cleanup`                                 | Remove intermediate files                                     |

### Requests and responses

Send `application/json` to store the request body as `input.json`. With
`multipart/form-data`, the `input` field supplies `input.json` and file
parts keep their uploaded filenames.

`execute` and `cancel` return `202 Accepted` when accepted and
`409 Conflict` when the action is unavailable. A run started through the API
continues after the HTTP request ends.

Cancellation of a queued run is synchronous and persists the cancelled state
before returning. Cancellation of an active run is asynchronous and applies
only to executions started by the same handler.

When shutdown begins, new execution requests return
`503 Service Unavailable`.

#### External failures

Send a JSON object containing an error message to `POST /fail`.

```json
{
  "error": "execution environment unavailable"
}
```

The endpoint calls `Run.Fail()` and returns `200 OK` with the updated
run state.

| Status code                 | Meaning                                       |
| --------------------------- | --------------------------------------------- |
| `200 OK`                    | The run was marked as failed                  |
| `400 Bad Request`           | Invalid body or missing error message         |
| `404 Not Found`             | The run was not found                         |
| `409 Conflict`              | The run is locked or in an invalid state      |
| `413 Content Too Large`     | The request exceeds the configured body limit |
| `500 Internal Server Error` | An unexpected internal error occurred         |

The error message must be a non-empty JSON string containing at least one
non-whitespace character. Unknown fields and trailing JSON values are
rejected.

An actively executing run cannot be failed through this endpoint.
Cancel the execution through its owner instead.

#### Configuration and validation

Task configurations use snake_case JSON keys. `config.output` and
`config.steps.<id>.depends_on` are always arrays, including `[]` when omitted
or empty in YAML.

Run inputs and interaction answers that fail schema validation return
`422 Unprocessable Entity`. Each detail includes a JSON Pointer `path`,
the schema `keyword`, and a human-readable `message`. An empty path refers
to the whole JSON value. A `required` error points to the missing field.

```json
{
  "error": "schema validation failed",
  "details": [
    {
      "path": "/title",
      "keyword": "minLength",
      "message": "Must not be empty."
    }
  ]
}
```

## Live updates

`run.Watch(ctx)` and the HTTP `/events` endpoint send initial snapshots followed
by changes. The stream ends when the run reaches a terminal state or the watch
is canceled. Act coalesces bursts of filesystem notifications and reconciles
the saved files once a second.

Events include `run.updated`, `step.updated`, `step.log`,
`interaction.created`, `interaction.answered`, `output.updated`, and `error`.

Go log events carry `[]byte`. SSE log events carry UTF-8 text and the chunk's
starting byte offset, including `offset: 0`. The SSE handler joins UTF-8
characters split across chunks and replaces each invalid byte with `?` to
preserve offsets.

On reconnect, Act sends fresh snapshots and replays logs from the beginning
unless you provide offsets. Use `run.WatchFrom(ctx, map[string]int64{"step": offset})`
or repeat the `log_offset=step:offset` query parameter for each step. The next
offset is the previous chunk's offset plus its byte length. For SSE in
JavaScript, use `new TextEncoder().encode(event.data).length` on the parsed
event's log text.

## Cleanup and compatibility

`Run.Cleanup()` and `POST /cleanup` remove run inputs and intermediate step
inputs and outputs. The saved definition, states, logs, interactions, and
published outputs remain available. `Run.Delete()` removes the entire run.
Both operations require a terminal state and return `204 No Content` over HTTP
on success. Stop active readers before deleting a run.

Existing tasks and saved runs can still use `definition/execat.yml`. When both
filenames are present, Act uses `definition/act.yml`. Convert older `agent`
and `ask` steps to `exec`. The current workflow format uses file-based
interactions in place of the former waiting status and agent events. Runs from
that earlier format require manual migration.
