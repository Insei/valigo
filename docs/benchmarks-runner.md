# Performance benchmark runner

The **Performance benchmarks** workflow runs GoValidBench on a persistent self-hosted runner with reserved physical CPUs and a fixed CPU frequency. It uploads the generated page and versioned results as artifacts and opens a result pull request when they change.

## Run a benchmark

Use **Actions → Performance benchmarks → Run workflow**. Only the trusted `main` branch is checked out, and only manual runs are accepted. Pull requests and releases do not start this workflow automatically.

By default the runner discovers the latest release of every library. It measures only new, missing or outdated versions; an existing result is reused when its adapter, inputs and environment fingerprints still match. This keeps the accepted history stable and makes incremental runs faster.

The optional `valigo_version` input additionally measures valigo from the current `main` checkout through a local module replacement. This measurement always refreshes and overwrites that exact version, even when cached results already exist. To publish a prerelease result, set the next tag, review and merge the result PR, then create the tag. Other versions remain unchanged.

The benchmark job has a 90-minute timeout and does not provision or delete infrastructure.

## Configuration

The runner uses the `valigo-performance-bench` label and must have Go, Node.js and the benchmark dependencies installed before the workflow is started. Its registration and benchmark jobs must remain restricted to this repository and workflow.

The `RUNNER_GITHUB_TOKEN` repository secret is used to open result pull requests. It needs permission to create branches and pull requests in `Insei/valigo`; administration permission is also needed when registering or deregistering self-hosted runners.

## Local checks

Run the standard project checks after changing the workflow or benchmark scripts:

```sh
go test -race ./...
mkdocs build --strict
```
