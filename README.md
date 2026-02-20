# k8swatcher

`k8swatcher` is a terminal-first Go CLI that streams real-time Kubernetes changes with curated noise filtering.

## Features

- Watches core progress signals: workloads, pods, and events
- Auto-discovers and watches namespaced CRDs
- All-namespaces default scope (override with namespace flags)
- Curated mode (default) suppresses low-signal update churn
- Raw mode for full-fidelity watch events
- Pretty timeline output (default) and JSON lines output

## Usage

```bash
go run ./cmd/k8swatcher [flags]
```

### Common flags

```bash
--context <name>
--kubeconfig <path>
--all-namespaces
--namespace <ns>          # repeatable, overrides --all-namespaces
--selector <labelSelector>
--mode curated|raw
--format pretty|json
--watch-core
--watch-crds
--crd-refresh-seconds <n>
--resync-seconds <n>
--timestamps time|rfc3339
--no-color
```

### Examples

Watch the current context across all namespaces:

```bash
go run ./cmd/k8swatcher
```

Watch one namespace with label filter:

```bash
go run ./cmd/k8swatcher --namespace infra --selector app=agent-runner
```

Stream JSON lines for automation:

```bash
go run ./cmd/k8swatcher --format json | jq
```

Target a specific EKS context:

```bash
go run ./cmd/k8swatcher --context arn:aws:eks:us-west-2:422940237045:cluster/dev-eng-1-us-west-2
```

## Notes

- Curated mode always emits add/delete events and meaningful update deltas.
- Event count-only churn is suppressed in curated mode.
- CRDs are refreshed periodically to pick up newly installed resources.

## Make targets

```bash
make build
make test
make install
```

- `make build` writes `bin/k8swatcher`.
- `make install` installs to `GOBIN` if set, otherwise `$(go env GOPATH)/bin`.
