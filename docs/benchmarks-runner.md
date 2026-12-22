# Benchmark runners

The benchmark workflows run the complete GoValidBench suite and open a pull request with the generated page and versioned results. Every run remeasures every configured version; old versions remain in `benchmarks/results`.

## AEZA ephemeral runner

- **Actions → AEZA benchmarks → Run workflow** starts a manual full run.
- The optional `valigo_version` input adds a prerelease measurement of valigo from `main`, stored under that exact version. Set it to the next tag, review and merge the result PR, then create that tag. Existing versions remain unchanged.

Only the trusted `main` branch is checked out for benchmarking. Pull requests do not start VMs. Releases do not trigger another measurement, so a reviewed prerelease result is not overwritten by a second run.

## GitHub configuration

Add two repository secrets:

- `AEZA_API_KEY` — an AEZA API v2 key with permission to order and delete servers.
- `RUNNER_GITHUB_TOKEN` — a fine-grained GitHub token with **Administration: read and write** on `Insei/valigo`, used to register and deregister self-hosted runners. It must also have permission to create pull requests with the generated benchmark results.

Optional repository variables:

- `AEZA_PRODUCT_ID` — default `150` (`MSK-3`: 4 dedicated vCPU, 8 GB RAM, 120 GB disk).
- `AEZA_OS` — default `debian_12`.

Run `python3 scripts/aeza_runner.py products` to inspect other currently available VPS plans. Choose a dedicated CPU plan for publication-quality measurements.

## Lifecycle

1. `provision` checks the provisioner tests, creates an hourly VM with auto-renewal disabled and registers a one-job runner.
2. `benchmark` installs nothing on a shared machine: it runs on the fresh VM, executes `scripts/bench-site.sh --latest --refresh`, optionally measures `valigo_version` from the valigo checkout, uploads artifacts and opens a result PR.
3. `cleanup` runs with `always()`, deregisters the runner and deletes the VM and temporary SSH key.

The benchmark job has a 60-minute timeout. Provisioning has a separate 25-minute timeout. The provisioner also deletes created resources after API, SSH or runner registration errors.

Temporary AEZA read and delete failures are retried. If an SSH key creation response is lost, the provisioner looks up the key by its unique name before retrying, and removes any such key when provisioning fails.

## Dedicated performance benchmark runner

The `Performance benchmarks` workflow runs the same suite on a persistent self-hosted runner with reserved physical CPUs and a fixed CPU frequency. It supports the same `valigo_version` input and produces the same artifacts and result PRs. It does not provision or delete infrastructure and has a 90-minute benchmark timeout.

The runner uses the `valigo-performance-bench` label and must have Go, Node.js and the benchmark dependencies installed before the workflow is started. Only the trusted `main` branch is checked out, and only manual runs are accepted. The runner's registration and benchmark jobs must remain restricted to this repository and workflow.

## Local checks

Put local credentials in the repository root's `.env`; Git ignores that file. Do not commit it.

```sh
AEZA_API_KEY=...
RUNNER_GITHUB_TOKEN=...
AEZA_PRODUCT_ID=150
AEZA_OS=debian_12
```

Then run:

```sh
python3 -m unittest discover -s scripts -p 'test_*.py'
python3 scripts/aeza_runner.py products
```

`create` and `delete` are real paid operations. `create` orders a VM, and `delete` uses `AEZA_SERVICE_ID`, `AEZA_SSH_KEY_ID` and `RUNNER_NAME` from the corresponding create output.
