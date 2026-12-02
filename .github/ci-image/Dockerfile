# The CI image (block CI4a, docs/plans/2026-12-02-ci4a-ci-image.md): what every job installs with apt today, built once
# by .github/workflows/ci-image.yml, pinned by digest in .github/ci-image-pin.env. Build locally: `mise run ci-image:build`
# (podman; the named context `scripts` is the repository's scripts folder, so the build context stays small).
# Every FROM is pinned by digest (`scripts/ci_image.py check`); the final stage is the Playwright image of the version
# frontend/package.json pins, which carries Node, git, zstd, pwuser (uid 1001) and every browser with its libraries.

FROM ubuntu:noble@sha256:261d8cb462e9e7dba34577fd5e443220b1d9cc650157958bbab4523a5c5124e2 AS iproute2
# iproute2 6.12.0 for `tc ... netem ... seed N` (Ubuntu 24.04 ships 6.1.0): built by the pinned, SHA-256-checked recipe.
RUN apt-get update \
 && DEBIAN_FRONTEND=noninteractive apt-get install -y --no-install-recommends build-essential bison flex pkg-config python3 ca-certificates xz-utils \
 && rm -rf /var/lib/apt/lists/*
COPY --from=scripts netsim/build-iproute2.sh /src/netsim/build-iproute2.sh
COPY --from=scripts fetch_pinned.py /src/fetch_pinned.py
RUN /src/netsim/build-iproute2.sh /opt/iproute2

FROM mcr.microsoft.com/playwright:v1.64.1-noble@sha256:2f05f8a734509a7b3f26a912639488ee08f58a7b292d14d62271bcff9038768f
USER root
# a build argument, not an ENV: the jobs must not inherit it
ARG DEBIAN_FRONTEND=noninteractive
# One layer: upgrade, then install packages.txt. `apt-get upgrade` is why the weekly rebuild exists (security fixes).
# dbus-user-session stays installed: the Playwright base carries it and GTK4 depends on it through dconf-service
# (apt-get purge -s dbus-user-session lists libgtk-4-dev among the removals); packages.txt does not name it.
RUN --mount=type=bind,source=packages.txt,target=/tmp/packages.txt \
    apt-get update \
 && apt-get upgrade -y \
 && sed 's/#.*//' /tmp/packages.txt | xargs -r apt-get install -y --no-install-recommends \
 && rm -rf /var/lib/apt/lists/*
COPY --from=iproute2 /opt/iproute2 /opt/iproute2
ENV PATH=/opt/iproute2/sbin:$PATH
ENV TC_LIB_DIR=/opt/iproute2/lib/tc
RUN echo 'pwuser ALL=(ALL) NOPASSWD:ALL' > /etc/sudoers.d/pwuser \
 && chmod 0440 /etc/sudoers.d/pwuser
ARG CI_INPUTS
LABEL org.opencontainers.image.source="https://github.com/oioio-space/inkwell"
LABEL io.inkwell.ci-inputs="${CI_INPUTS}"
USER pwuser
