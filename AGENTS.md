# Agents and contributors

`CLAUDE.md` is a symlink to this file.

## What this is

The small container images the Holos platform runs itself, each built from a
top-level directory of its own, and released, signed, to
`ghcr.io/holos-run/<image>` by the Release workflow (README.md). The release
process is that of holos-run/machines-api-release, with the same maintainer
and co-signing keys and a cosign key of its own.

- `<image>/`: one image. Its `Dockerfile` builds it, with the directory as
  the build context, and nothing outside it.
- `.github/workflows/release.yaml`: the Release workflow, dispatched by a
  maintainer with an image and a version after pushing a signed tag
  `<image>/vX.Y.Z`.
- `.github/workflows/ci.yaml`: builds every image directory on each pull
  request and push to main, pushing nothing.
- `.github/workflows/dco.yml`: the shared DCO check.
- `scripts/check-image`: the rules below that a build can check, run by CI
  and by the Release workflow's build job.
- `signing-keys/`: the public keys every release is checked against. Change
  them only as README.md says, through a reviewed pull request.

## Add an image

1. Make a top-level directory named for the image: lower-case letters and
   digits, in words joined by single dashes, such as `start`. The name is
   the image's, `ghcr.io/holos-run/<name>`, and the prefix of its release
   tags.
2. Write `<name>/Dockerfile`, which builds the image from `<name>/` alone,
   for linux/amd64 and linux/arm64. A `RUN` in an arm64 stage runs under
   emulation, so prefer stages that run on `$BUILDPLATFORM` and copy their
   output into the final stage.
3. Add a row to the image table in README.md: the image, its directory and
   what it is.
4. Add the directory to the `docker` entry of `.github/dependabot.yml`, so
   Dependabot proposes updates of the base image digests. The first image
   adds the entry itself:

   ```yaml
     - package-ecosystem: docker
       directories:
         - /<name>
       schedule:
         interval: weekly
   ```

   Dependabot is given each image directory by name, not a pattern such as
   `/*`, which would match `.github/`, `scripts/` and `signing-keys/` too.
   An image directory that holds a `go.mod` is added to the `gomod` entry
   too, in the same way, so Dependabot proposes updates of its modules.
5. Open a pull request. CI builds the image as a release would and runs
   `scripts/check-image` on it. To check it locally:

   ```sh
   docker buildx build --platform linux/amd64,linux/arm64 --provenance=false \
     --output type=oci,dest=/tmp/layout,tar=false <name>
   scripts/check-image <name> /tmp/layout
   ```

   which needs a builder that exports a multi-platform OCI layout, such as
   one made with `docker buildx create --driver docker-container --use`.

A release of the new image is a maintainer's act (README.md, Release). After
an image's first release, an organization owner makes its package public
(README.md, One-time setup, step 6).

## Rules

- **Images run as non-root.** The final stage sets `USER` to a user other
  than root or 0, such as `65532:65532`; `scripts/check-image` refuses an
  image whose config runs as root, `0` or `00` alike.
- **Base images are pinned by digest.** Every image a Dockerfile names is
  `name:tag@sha256:<digest>`: a `# syntax=` directive, each `FROM`, and
  each `COPY --from=`, `ADD --from=` and `RUN --mount=...,from=`, unless it
  names an earlier stage, by name or index, or is `FROM scratch`.
  `scripts/check-image` refuses anything else, and an `# escape=` directive.
  Dependabot proposes the digest updates.
- **Small and self-contained.** An image holds what it serves or runs, and
  nothing that reads a secret at build time. No build argument, secret or
  network fetch that the directory does not pin, but `VERSION`: the Release
  workflow passes the release version, `vX.Y.Z`, as the build argument
  `VERSION`, which an image may declare with `ARG VERSION=dev` to show it.
- **No secrets** in an image, a Dockerfile, a workflow log or this
  repository. The signing secrets live only in the `release` environment.
- **Actions are pinned by full commit SHA**, with the version in a comment,
  and every workflow starts from `permissions: {}`, each job asking for
  what it needs.
- **Workflows**: check a change with `actionlint` (with `shellcheck` on
  `PATH`) before a pull request. Never add a `pull_request` or other
  trigger to the Release workflow, and never give the build job a secret, a
  registry login or a token that can write.
- **Release tags are never moved or reused.** A failed release is fixed by
  the next patch version, or as README.md, Release, says.

## Pull requests

`main` takes changes by pull request only. Each pull request must pass the
DCO check (`dco / dco`) and CI (`Images`).

## Commits

Sign every commit with GPG and give it a DCO sign-off: `git commit -s -S`.
Write the subject in the imperative, and say why in a wrapped body above the
`Signed-off-by` trailer.
