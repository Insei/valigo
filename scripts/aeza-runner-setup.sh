#!/usr/bin/env bash
set -euo pipefail

export DEBIAN_FRONTEND=noninteractive
apt-get update
apt-get install -y ca-certificates curl git jq python3 tar unzip libicu-dev

goVersion=${GO_VERSION:-1.27.0}
curl -fsSL "https://go.dev/dl/go${goVersion}.linux-amd64.tar.gz" -o /tmp/go.tar.gz
rm -rf /usr/local/go
tar -C /usr/local -xzf /tmp/go.tar.gz
ln -sf /usr/local/go/bin/go /usr/local/bin/go

curl -fsSL https://deb.nodesource.com/setup_24.x | bash -
apt-get install -y nodejs

installLatest() {
	repository=$1
	prefix=$2
	suffix=$3
	version=$(curl -fsSL "https://api.github.com/repos/${repository}/releases/latest" | python3 -c 'import json,sys; print(json.load(sys.stdin)["tag_name"].lstrip("v"))')
	curl -fsSL "https://github.com/${repository}/releases/download/v${version}/${prefix}${version}${suffix}.tar.gz" -o /tmp/release.tar.gz
}

installLatest actions/runner actions-runner-linux-x64- ""
install -d -o runner -g runner /opt/actions-runner 2>/dev/null || {
	useradd --create-home --shell /bin/bash runner
	install -d -o runner -g runner /opt/actions-runner
}
tar -C /opt/actions-runner -xzf /tmp/release.tar.gz
chown -R runner:runner /opt/actions-runner

installLatest cli/cli gh_ "_linux_amd64"
tar -C /tmp -xzf /tmp/release.tar.gz
install "/tmp/gh_${version}_linux_amd64/bin/gh" /usr/local/bin/gh

cd /opt/actions-runner
runuser -u runner -- ./config.sh \
	--url "https://github.com/${GITHUB_REPOSITORY}" \
	--token "$RUNNER_REGISTRATION_TOKEN" \
	--name "$RUNNER_NAME" \
	--labels "$RUNNER_NAME" \
	--unattended \
	--ephemeral
systemd-run --unit="$RUNNER_NAME" --uid=runner --working-directory=/opt/actions-runner /opt/actions-runner/run.sh

go version
node --version
npm --version
gh --version
