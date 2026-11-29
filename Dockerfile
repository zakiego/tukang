# One image for every part of Tukang. `tukang serve` runs from it with the
# Docker socket mounted, and starts each job's runner container from the very
# same image with `tukang job`.
#
#   docker build -t tukang .
#
# The base is GitHub's own runner image (Ubuntu 24.04), so the runner itself
# comes straight from GitHub. Bump RUNNER_VERSION when GitHub stops accepting
# the old one; the runners never update themselves.
ARG RUNNER_VERSION=2.338.2

FROM golang:1.26.11-bookworm AS build
WORKDIR /src
COPY apps/server/go.mod ./
RUN go mod download
COPY apps/server/ ./
ARG VERSION=0.0.0-dev
RUN CGO_ENABLED=0 go build -trimpath -ldflags "-s -w -X main.version=${VERSION}" -o /out/tukang ./cmd/tukang

FROM ghcr.io/actions/actions-runner:${RUNNER_VERSION}
USER root
# GitHub's hosted ubuntu-latest has these, and many workflows assume them:
# compilers for cgo and native node modules, archive tools for setup-* actions,
# and an ssh client for gates that hold a lock on another machine.
RUN apt-get update \
 && apt-get install -y --no-install-recommends build-essential xz-utils zstd openssh-client \
 && rm -rf /var/lib/apt/lists/* \
 && mkdir -p /opt/hostedtoolcache /data \
 && chown runner:runner /opt/hostedtoolcache
# Hosted runners have Node preinstalled, and jobs without setup-node call npx.
COPY --from=node:24.16.0-bookworm-slim /usr/local/bin/node /usr/local/bin/node
COPY --from=node:24.16.0-bookworm-slim /usr/local/lib/node_modules /usr/local/lib/node_modules
RUN ln -s ../lib/node_modules/npm/bin/npm-cli.js /usr/local/bin/npm \
 && ln -s ../lib/node_modules/npm/bin/npx-cli.js /usr/local/bin/npx \
 && ln -s ../lib/node_modules/corepack/dist/corepack.js /usr/local/bin/corepack
COPY --from=build /out/tukang /usr/local/bin/tukang
# The runner only runs hooks that are shell or PowerShell scripts.
RUN printf '#!/bin/sh\nexec /usr/local/bin/tukang hook\n' > /usr/local/bin/tukang-hook.sh \
 && chmod 755 /usr/local/bin/tukang-hook.sh

ENV RUNNER_TOOL_CACHE=/opt/hostedtoolcache \
    AGENT_TOOLSDIRECTORY=/opt/hostedtoolcache \
    ACTIONS_RUNNER_HOOK_JOB_STARTED=/usr/local/bin/tukang-hook.sh
# serve needs the Docker socket, so compose.yaml runs it as root. Job
# containers run as the unprivileged runner user.
USER runner
EXPOSE 8080
ENTRYPOINT ["/usr/local/bin/tukang"]
CMD ["serve"]
