# The machine CI's Linux jobs run on, the go job and the walks, ported
# from FrameFairy's docker/ci/Dockerfile: Ubuntu 24.04, the runners' own
# system, with every system package they use, Go, Node, golangci-lint and the
# Chromium the pinned Playwright drives, with its libraries and fonts,
# already installed, in two images of this one file, on one base. A job that runs in
# one downloads nothing from Ubuntu's mirror, which held the walks past
# their limit on 3 December 2026 (#163) and took 30 s to over 3 minutes
# before that (#97).
#
# .github/workflows/ci-image.yml builds it and keeps it in GitHub's
# container registry, tagged by a sum of this file and of the Playwright
# version in web/package-lock.json. So a change to either makes a new
# image and an unchanged one is pulled as it is. A file this one comes to
# read must join that sum, in cmd/speakertrail-release/ciimage.go, or a
# change to it reuses the old image. Go is in it, the version go.mod names, and
# Node, the version .node-version names, so a job in it downloads neither.
# .github/actions/prepare takes each from here when it is the one named,
# and sets up the one named otherwise. Unlike FrameFairy's, whose jobs
# take Node from the runner's tool cache: that holds only the newest Node
# 22, so once a runner image moves past .node-version every job would
# download Node again.
#
# Left out of FrameFairy's, since Speaker Trail has no use for them: the
# packages that build the ffmpeg it ships, meson, nasm and patchelf among
# them, libsoup, the speech library's archive, the base image without
# tools, the image with WebKit for its nightly walks, and zizmor, which
# comes with the check of its own still to be ported, see Keeping up in
# docs/BUILD.md.
#
# The images below are pinned to a digest, so the same file always means
# the same image. Moving them is a change to this file, which builds anew.
# Dependabot moves Ubuntu's and Go's once a week, see
# .github/dependabot.yml. Go's is the very Go go.mod names, and moves
# with it and scripts/cloud-setup.sh. Node's it cannot, since .node-version must move
# with it, so Node moves by hand.
FROM node:22.23.5-bookworm-slim@sha256:e9f565d32859f0cbfb52125eafe8be39390f24dac302dc3cdf566e8ba3ab21ee AS node

FROM golang:1.27.5-bookworm@sha256:d4287285014a0f2664e06158c254c19ac707abbdc2120e66cf6a5b6b6d29ed8f AS go

FROM ubuntu:24.04@sha256:168a88cc61bdd95c8f871e3903d4e0a525e340c2b28a70dadd6d1503ecc7c391 AS base

# Every package comes from Ubuntu's archive of the day the image is
# built. The image is built once for each sum of this file and kept in
# the registry, so what the jobs run stays the same until this file
# changes, and the base images' digests pin the rest.
#
# What a runner has and an Ubuntu image does not: a compiler, git for the
# checkout, ps, curl and the certificates it checks https against, xz and
# zstd, the last for actions/cache, which keeps what it saves with zstd
# when it finds it. GTK and WebKit, which the app's window links on
# Linux, with pkg-config to find them. man-db would index every manual
# page installed, and nobody reads one here. A download that stalls is
# tried again rather than waited on, and a list the archive did not hand
# over stops the build there: apt only warns of it, and then finds none
# of the packages.
ENV LANG=C.UTF-8
RUN rm -f /var/lib/man-db/auto-update && \
	printf '%s\n' 'Acquire::Retries "3";' 'Acquire::http::Timeout "20";' >/etc/apt/apt.conf.d/99ci-retries && \
	apt-get -q update --error-on=any && \
	apt-get -q install -y --no-install-recommends \
		pkg-config libgtk-4-dev libwebkitgtk-6.0-dev \
		build-essential ca-certificates curl git procps xz-utils zstd && \
	rm -rf /etc/apt/apt.conf.d/99ci-retries /var/lib/apt/lists/*

# Go and Node, from the official images above, see the head of this file.
# Node with npm and npx, which link into its own folder.
COPY --from=go /usr/local/go /usr/local/go
COPY --from=node /usr/local/bin/node /usr/local/bin/node
COPY --from=node /usr/local/lib/node_modules/npm /usr/local/lib/node_modules/npm
RUN ln -s ../lib/node_modules/npm/bin/npm-cli.js /usr/local/bin/npm && \
	ln -s ../lib/node_modules/npm/bin/npx-cli.js /usr/local/bin/npx
ENV PATH=/usr/local/go/bin:$PATH SPEAKERTRAIL_CI_GO=/usr/local/go/bin/go SPEAKERTRAIL_CI_NODE=/usr/local/bin/node

LABEL org.opencontainers.image.source=https://github.com/timmrkz/speakertrail
LABEL org.opencontainers.image.description="The machine speakertrail's Linux CI jobs run on"

# The checkers' machine is the one above with golangci-lint, which make
# lint runs in the go job, and osv-scanner, which security.yml runs, each
# in a folder named for its version and checked against its
# sha256. make fetched golangci-lint from GitHub in every go job. Both are
# taken from SPEAKERTRAIL_CI_TOOLS, a job fails when it lacks the version
# the Makefile or security.yml pins, and internal/workflows fails when
# the pins and this file part, so raising one is a line here too.
FROM base AS checkers
ENV SPEAKERTRAIL_CI_TOOLS=/opt/ci-tools
RUN tmp=$(mktemp -d) && cd "$tmp" && \
	fetch() { curl -sSfL --retry 3 --retry-all-errors -o "$1" "$2" && echo "$3  $1" | sha256sum -c -; } && \
	fetch golangci-lint.tar.gz https://github.com/golangci/golangci-lint/releases/download/v2.14.0/golangci-lint-2.14.0-linux-amd64.tar.gz \
		ab90aeb7b066f92a33415b638a50fe5344bbb75a0d32ad30cc248d88f81032ab && \
	fetch osv-scanner https://github.com/google/osv-scanner/releases/download/v2.7.1/osv-scanner_linux_amd64 \
		fb7dab19a8bd9bbe5c3189f09d4b7ee1820c9553a23bac202648a56efd2f6ee8 && \
	tar -xzf golangci-lint.tar.gz && \
	install -D golangci-lint-2.14.0-linux-amd64/golangci-lint /opt/ci-tools/golangci-lint-2.14.0/golangci-lint && \
	install -D osv-scanner /opt/ci-tools/osv-scanner-2.7.1/osv-scanner && \
	cd / && rm -rf "$tmp"

# The walks' machine is the first one above, without the checkers, with
# Chromium for the Playwright the interface pins, with the libraries and
# fonts it needs, in the place Playwright's own images keep them. Of
# Chromium only its headless shell, which is the one a headless launch
# runs, as the walks' is: the full browser beside it would add some 170
# MB to every pull and never start.
FROM base AS walks
ARG PLAYWRIGHT
ENV PLAYWRIGHT_BROWSERS_PATH=/ms-playwright
RUN test -n "$PLAYWRIGHT" && \
	npx --yes "playwright@$PLAYWRIGHT" install --with-deps --only-shell chromium && \
	rm -rf /root/.npm /var/lib/apt/lists/*
