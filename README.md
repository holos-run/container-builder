# container-builder

The small container images the Holos platform runs itself, each built from a
directory of its own in this repository, and released, signed, by this
repository's Release workflow,
[`.github/workflows/release.yaml`](.github/workflows/release.yaml).

| Image | Directory | What it is |
| --- | --- | --- |
| `ghcr.io/holos-run/start` | [`start/`](start) | a cluster's start page: one HTML page of links, from a data file the cluster mounts |

Each image is released as `ghcr.io/holos-run/<image>:vX.Y.Z`, multi-arch
(linux/amd64, linux/arm64), signed with cosign, with a GitHub release
`<image>/vX.Y.Z` here that holds:

| Asset | What it is |
| --- | --- |
| `digests`, `digests.asc` | the image as `ghcr.io/holos-run/<image>@sha256:<digest>`, and its signature by the Holos project co-signing key |
| `cosign.pub`, `cosign.pub.asc` | the cosign public key the image is verified with, and its signature by the co-signing key; the same files as in [`signing-keys/`](signing-keys) |

## Where trust comes from

Every check below ends at keys the owner, Jeff McCune, makes and controls,
committed in [`signing-keys/`](signing-keys). Nothing depends on GitHub
attestations or on Sigstore's public-good services: cosign signs with a key
of its own, uploads nothing to the Rekor transparency log and asks Fulcio for
no certificate.

| File | What it is |
| --- | --- |
| `signing-keys/maintainers/7716CCA9F8F7BE25.asc` | the owner's personal OpenPGP key, fingerprint `6BEC F977 6F93 E9F8 7BE9  A2B8 7716 CCA9 F8F7 BE25`. It signs each release tag here. |
| `signing-keys/maintainers/9367030A05E132E6.asc` | the owner's OpenPGP key, fingerprint `92D9 88D1 D482 0C4C ABF1  45E9 9367 030A 05E1 32E6`, which certifies the co-signing key. |
| `signing-keys/cosigning.asc` | the Holos project co-signing key, an OpenPGP key that signs `digests` of every release, with its certification by 9367030A05E132E6. |
| `signing-keys/cosigning.fpr` | the co-signing key's fingerprint, which the workflow holds its secret key to. |
| `signing-keys/cosign.pub` | the cosign public key the images are verified with. |
| `signing-keys/cosign.pub.asc` | the co-signing key's signature of `cosign.pub`. |

So a person who trusts 9367030A05E132E6, by its fingerprint above, checked
out of band, can check the co-signing key, through it the digest of each
image, and through `cosign.pub.asc` the cosign key that signs the images
themselves.

What a signature says, and what it does not: the release tag was signed by a
maintainer, and the image is what this repository's Release workflow built
from the image's directory at that tag and published. The build itself is
trusted: it runs the directory's Dockerfile, with the base images it pins by
digest, on a GitHub-hosted runner, and the signatures vouch for its output,
not for a reproducible build or for those base images. The workflow keeps
that build away from the keys: it runs on one machine, with no secret, no
registry login and a token that can only read this repository, and the
signing runs on another machine that never runs any of it.

## Verify

Once, import the owner's key and the co-signing key, and check the
certification:

```sh
git clone https://github.com/holos-run/container-builder
cd container-builder
gpg --import signing-keys/maintainers/9367030A05E132E6.asc
gpg --fingerprint 9367030A05E132E6    # must be 92D9 88D1 D482 0C4C ABF1  45E9 9367 030A 05E1 32E6
gpg --import signing-keys/cosigning.asc
gpg --check-signatures "$(cat signing-keys/cosigning.fpr)"
```

The last command must list a `sig!` line by `9367030A05E132E6` on the
co-signing key's user ID: the owner's good certification. To have gpg show
the co-signing key's signatures as fully valid, rather than of unknown
validity, certify it yourself with
`gpg --quick-lsign-key "$(cat signing-keys/cosigning.fpr)"`, or mark
9367030A05E132E6 as trusted with `gpg --edit-key 9367030A05E132E6 trust`.

Then, for a release, check the digest and the cosign key, then the image:

```sh
image=start v=vX.Y.Z
gh release download "$image/$v" -R holos-run/container-builder -p digests -p digests.asc
gpg --verify digests.asc digests
gpg --verify signing-keys/cosign.pub.asc signing-keys/cosign.pub
cat digests
cosign verify --key signing-keys/cosign.pub --insecure-ignore-tlog=true \
  "$(cat digests)"
```

`gpg --verify` must report a good signature from the Holos project
co-signing key, with its fingerprint as in `signing-keys/cosigning.fpr`.
`cosign verify` needs cosign v3 or later. `--insecure-ignore-tlog=true` is
needed because no signature is in a transparency log: the cosign key, which
the co-signing key vouches for, is the whole of the trust. An image tag
alone is not to be trusted, since anyone who can write to the package could
push one: pull and deploy the image only by the digest of a `digests` whose
`digests.asc` verified, and that cosign verified. Without `gh`, `curl -fsSLO` each file from
`https://github.com/holos-run/container-builder/releases/download/$image/$v/`.

To check the tag a release was built from, in the clone:

```sh
gpg --import signing-keys/maintainers/7716CCA9F8F7BE25.asc
git fetch origin tag "$image/$v"
git tag -v "$image/$v"
```

## Release

A release of one image is a signed tag here and a dispatch. Only a
maintainer, whose key is in [`signing-keys/maintainers/`](signing-keys/maintainers),
makes one.

1. Tag a commit of main with an annotated tag `<image>/vX.Y.Z`, signed by a
   key in `signing-keys/maintainers/`, and push it:

   ```sh
   git fetch origin
   git tag -s -u 7716CCA9F8F7BE25 <image>/vX.Y.Z -m <image>/vX.Y.Z origin/main
   git push origin <image>/vX.Y.Z
   ```

2. Dispatch the Release workflow, from main:

   ```sh
   gh workflow run release.yaml -R holos-run/container-builder \
     -f image=<image> -f version=vX.Y.Z
   gh run watch -R holos-run/container-builder
   ```

Each image has versions of its own: `start/v1.0.0` and another image's
`v1.0.0` are unrelated. The workflow has two jobs, on two machines.

**build**, with no secret, a token that can only read this repository and no
registry login:

1. refuses an `image` that is not lower-case letters and digits, in words
   joined by single dashes, or a `version` that is not `vX.Y.Z`;
2. checks this repository out at the tag and, in a step of its own before
   anything of that checkout is built, refuses a tag that is lightweight,
   names another commit or another image or version, is not on main, or is
   not signed by a key in `signing-keys/maintainers/` (of the dispatched
   commit, not of the tag), and an `image` that is not a directory holding a
   Dockerfile at the tag;
3. builds `<image>/Dockerfile` with docker buildx, with `<image>/` as the
   context and the version as the build argument `VERSION`, for linux/amd64
   and linux/arm64, into an OCI image layout, dated by the tagged commit;
   pushes nothing, and runs `scripts/check-image`, which refuses a base image not pinned by digest, a missing platform and
   an image that runs as root;
4. uploads the layout as the workflow artifact `image`, kept for one day.

**publish**, in the `release` environment, which holds only the signing
secrets, with write access to this repository's contents and to the
packages. It never checks out the tag and runs nothing of the build: only
the workflow's own scripts, gpg, and crane and cosign at pinned versions
checked against their sha256.

1. checks the signing secrets against the public keys here: the co-signing
   key must be the one `cosigning.fpr` names, open with its passphrase and
   verify with `cosigning.asc`, which must carry a maintainer's
   certification; `cosign.pub.asc` must be its signature of `cosign.pub`;
   and the cosign key must be the private half of `cosign.pub`;
2. refuses a release made twice: the tag must still name the commit the
   build job built, no release or draft may exist for it, and
   `ghcr.io/holos-run/<image>:vX.Y.Z` must not exist;
3. accepts from the artifact only the files of an OCI image layout, as plain
   files, and checks it holds one image index for linux/amd64 and
   linux/arm64 whose blob has the digest its `index.json` names;
4. pushes the layout with crane, checks the push and the registry's answer
   for the version tag are that digest, writes `digests` from it, signs
   `digests` with the co-signing key and the image digest with cosign, and
   verifies every signature with the keys here;
5. creates a draft release on the tag, uploads `digests`, `digests.asc`,
   `cosign.pub` and `cosign.pub.asc` to it by its id, downloads each back and
   compares it byte for byte with what was signed, checks the draft holds
   nothing else, and publishes it. No release is marked latest: the
   releases of every image share this repository.

Publishing is the last step, so a failed run leaves at most a draft and an
image tag no release names, never a published, unsigned release. Delete such
a draft (`gh release delete <image>/vX.Y.Z -R holos-run/container-builder`),
which leaves the tag. If the run got as far as pushing the image, the
version cannot be dispatched again, since a release never overwrites an
image tag: release the next patch version from a new tag, or have an
organization owner delete that version of the package first. Never move or
reuse a release tag.

This workflow runs only on `workflow_dispatch`, from main. There is no pull
request trigger: the repository is public, and code from a pull request must
never run with the signing keys or a token that can publish. CI,
[`.github/workflows/ci.yaml`](.github/workflows/ci.yaml), builds every image
directory on each pull request and push to main, as the Release workflow
builds it, with no secret and no push. A change to a workflow or to
`signing-keys/` is a reviewed pull request to main; the ruleset below
requires one.

## Add an image

See [AGENTS.md](AGENTS.md): a top-level directory named for the image, a
Dockerfile in it that pins each base image by digest and sets a `USER` other
than root, and a row in the table above.

## One-time setup

Made once by an organization owner, on a machine that holds the owner's key
9367030A05E132E6. Work in a directory outside any repository, keep the secret
keys and their passphrases offline, and delete the working copies when the
secrets are stored.

The keys came first:

- **The Holos project co-signing key.** gpg asks for a passphrase for the new
  key; choose a long random one. Keep the revocation certificate that gpg
  writes to `~/.gnupg/openpgp-revocs.d/$FPR.rev` offline too. Do not export
  `cosigning.asc` with `export-minimal`: that drops the certification.

  ```sh
  gpg --quick-gen-key "Holos Project (Co-Signing Key) <co-signing-key@holos.run>" ed25519 sign never
  FPR="$(gpg --with-colons --list-keys "co-signing-key@holos.run" | awk -F: '$1=="fpr"{print $10; exit}')"
  gpg --local-user 9367030A05E132E6 --quick-sign-key "$FPR"
  gpg --armor --export-options export-clean --export "$FPR" > cosigning.asc
  echo "$FPR" > cosigning.fpr
  gpg --armor --export-secret-keys "$FPR" > cosigning.secret.asc
  ```

- **The cosign key pair**, with a long random password, its public key signed
  with the co-signing key:

  ```sh
  cosign generate-key-pair
  gpg --local-user "$FPR" --armor --detach-sign --output cosign.pub.asc cosign.pub
  ```

Commit `cosigning.asc`, `cosigning.fpr`, `cosign.pub` and `cosign.pub.asc` to
`signing-keys/` through a reviewed pull request. Never commit `cosign.key` or
`cosigning.secret.asc`.

1. **Environment.** Create `release`, deployable from main only:

   ```sh
   R=holos-run/container-builder
   gh api -X PUT "repos/$R/environments/release" \
     -F 'deployment_branch_policy[protected_branches]=false' \
     -F 'deployment_branch_policy[custom_branch_policies]=true'
   gh api -X POST "repos/$R/environments/release/deployment-branch-policies" \
     -f name=main -f type=branch
   ```

   The build job holds no secret, so there is no `build` environment. A
   required reviewer on `release` (Settings, Environments, release) is
   optional. With one, each publish waits for a person's approval, which
   stops a run nobody meant but also stops a release an agent runs
   unattended; without one, anyone who can push to main can publish.

2. **Secrets.** `release` holds only the four signing secrets: the co-signing
   key and its passphrase, and the cosign key and its password:

   ```sh
   gh secret set HOLOS_COSIGNING_GPG_KEY --env release -R "$R" < cosigning.secret.asc
   gh secret set HOLOS_COSIGNING_GPG_PASSPHRASE --env release -R "$R"   # paste the passphrase
   gh secret set COSIGN_KEY --env release -R "$R" < cosign.key
   gh secret set COSIGN_PASSWORD --env release -R "$R"                  # paste the password
   ```

   Set no repository-level secrets.

3. **Rulesets.** On main: no deletion, no force push, and a pull request
   before every change, so the workflows and `signing-keys/` change only by
   review, with the DCO check (`dco / dco`) and CI (`Images`) required. On
   the release tags, `<image>/v*`: no update and no deletion. Creating a tag
   stays open to a maintainer, who pushes the signed tag.

   ```sh
   gh api -X POST "repos/$R/rulesets" --input - <<'EOF'
   {"name": "main", "target": "branch", "enforcement": "active",
    "conditions": {"ref_name": {"include": ["~DEFAULT_BRANCH"], "exclude": []}},
    "rules": [{"type": "deletion"}, {"type": "non_fast_forward"},
      {"type": "pull_request", "parameters": {
        "required_approving_review_count": 0, "dismiss_stale_reviews_on_push": true,
        "require_code_owner_review": false, "require_last_push_approval": false,
        "required_review_thread_resolution": false}},
      {"type": "required_status_checks", "parameters": {
        "strict_required_status_checks_policy": false,
        "required_status_checks": [{"context": "dco / dco"}, {"context": "Images"}]}}]}
   EOF
   gh api -X POST "repos/$R/rulesets" --input - <<'EOF'
   {"name": "release tags", "target": "tag", "enforcement": "active",
    "conditions": {"ref_name": {"include": ["refs/tags/*/v*"], "exclude": []}},
    "rules": [{"type": "update"}, {"type": "deletion"}]}
   EOF
   ```

   Raise `required_approving_review_count` once there is a second
   maintainer.

4. **Immutable releases.** In Settings, General, Releases, turn on release
   immutability (or `gh api -X PUT "repos/$R/immutable-releases"`), so a
   published release's assets and tag never change. The workflow fills a
   draft and publishes it last, which immutability allows. GitHub also
   records its own attestation of each immutable release; nothing here
   relies on it.

5. **Actions.** In Settings, Actions, General, keep the workflow
   permissions read-only by default (the workflows ask for what they need)
   and leave "Allow GitHub Actions to create and approve pull requests" off.

6. **Packages, for each image.** The image and its cosign signature are
   pushed with the job's `GITHUB_TOKEN`. A package that does not exist yet is
   made by the first release, linked to this repository, which then has
   write access to it; it starts private, so after that release make it
   public (the package's settings, Change visibility). A package that exists
   already, such as one pushed from another repository, must grant this
   repository access first: Package settings, Manage Actions access, Add
   repository, `container-builder`, role **Write**, with "Inherit access from
   source repository" off.

To add or retire a maintainer, commit the ASCII-armored public key to
`signing-keys/maintainers/` as `<key ID>.asc`
(`gpg --armor --export-options export-minimal --export <key ID>`), or remove
it, through a reviewed pull request. The co-signing key is the
Holos project's, and also signed the releases of the archived
holos-run/machines-api-release. The cosign key is this repository's alone.

## License

This repository is licensed under the Apache License, Version 2.0; see
[LICENSE](LICENSE). Each image also holds the software of its base images,
under their own licenses.
