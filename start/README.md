# start

`ghcr.io/holos-run/start` serves a cluster's start page: one HTML page of
links to what runs on the cluster, the platform's own services and the apps
on it. The page is made from a Go template built into the binary and a data
file the cluster mounts, `/etc/start/start.yaml`. holos-run/distro renders the
data file, as a ConfigMap, from the hosts of the cluster's ingress gateway.

The page uses no JavaScript and loads nothing: its style is inline, with no
web font, image or CDN, so it works on a network with no way out. It follows
the reader's light or dark preference.

## Data file

```yaml
cluster: marina                # required: the page's heading
domain: marina.bank.internal   # optional: shown under the heading
groups:                        # optional: the order of the groups on the page
  - Apps
  - Platform
links:                         # optional: the page's links
  - title: Onyx (live)         # required
    url: https://onyx-6fb7-live.app.marina.bank.internal/  # required, https
    description: The live Onyx app, from the fork's default branch  # optional
    group: Apps                # optional; a link with none is in "Other"
  - title: Argo CD
    url: https://argocd.marina.bank.internal/
    description: Applications and their sync status
    group: Platform
commands:                      # optional: shell commands, after the links
  - title: Get jeff's password # required
    description: The password jeff signs in to Keycloak with  # optional
    command: |                 # required; may run over many lines
      kubectl --kubeconfig ~/.config/holos/talos/marina/kubeconfig \
        --namespace keycloak get secret seabank-user-jeff -o json \
        | decode \
        | jq .password -r
```

[`example.yaml`](example.yaml) is a longer example.

| Field | Required | What it is |
| --- | --- | --- |
| `cluster` | yes | the cluster's name, the page's heading and title |
| `domain` | no | the cluster's ingress domain, shown under the heading |
| `groups` | no | group names, each once, in the order their sections appear |
| `links` | no | the links; with none, the page says so |
| `links[].title` | yes | the link's text |
| `links[].url` | yes | an absolute `https://` URL with a host |
| `links[].description` | no | one line about the link |
| `links[].group` | no | the section the link is in; `Other` when empty |
| `commands` | no | shell commands, shown after the links |
| `commands[].title` | yes | the command's heading |
| `commands[].description` | no | one line about the command |
| `certificate` | no | the cluster's root certificate, offered for download (below) |
| `certificate.title` | yes | its name on the page and in the profile |
| `certificate.description` | no | one line about it |
| `certificate.file` | yes | the absolute path of a PEM file of CA certificates only, such as a mounted trust bundle |
| `commands[].command` | yes | the command's text, shown as given, without its trailing line endings |

The page has one section for each group that has a link: first those that
`groups` names, in its order, then the others in the order their first link
appears, with `Other` last unless `groups` places it. A group in `groups`
with no link is left out. Within a section, links keep the file's order. Each
link is a card with its title, its description and its URL's host.

The commands follow the links, in one section, `Commands`, in the file's
order. Each is a card with its title, its description and its text in a code
block of its own. The page has no script, so there is no copy button: one
click on a code block selects the whole of it (`user-select: all`), ready to
copy.

The file is read strictly: a field it does not know, a key given twice, a
value of the wrong type, a link without a title or URL, a command without a title or text, a URL that is not
`https`, and a group named twice in `groups` are each an error, and every
error in the file is reported at once.

## Certificate

With `certificate`, the page has a `Certificate` section that links two
downloads of the file's certificates, and steps to trust them:

| Path | Answer |
| --- | --- |
| `/ca.crt` | the certificates in PEM, `application/x-x509-ca-cert` |
| `/ca.mobileconfig` | an unsigned Apple configuration profile with a `com.apple.security.root` payload for each certificate, `application/x-apple-aspen-config` |

Safari on iPhone and iPad offers to install the profile from Settings.
iOS trusts the root for TLS only once it is turned on under Settings >
General > About > Certificate Trust Settings, which the page says. The
profile's identifiers and UUIDs are made from the certificates, so a second
install replaces the first. The file is read with the data file, and again
when it changes; a file that holds anything but CA certificates is an error,
as a bad data file is. Without `certificate` both paths are a 404.

## Reload

start reads the file at start and again every `-reload-interval` (5s). It
follows symlinks, so a ConfigMap update, where the kubelet points the
volume's `..data` symlink at a new directory, is read as a change of the
file, as is any other write.

- A file that cannot be read or is not valid at start is a fatal error: start
  exits 1 and logs why.
- A file that cannot be read or is not valid on a reload leaves the last good
  page in place, and is logged once until it changes. `/healthz` still
  answers 200, since the page is still served: a bad ConfigMap is not a
  reason to restart the pod, and a restart would only fail on the same file.

## HTTP

| Path | Answer |
| --- | --- |
| `/` | the page, `text/html` |
| `/healthz` | `ok`, for the liveness and readiness probes |
| `/ca.crt`, `/ca.mobileconfig` | the certificate downloads, with `certificate` (Certificate) |
| anything else | 404 |

Each takes `GET` and `HEAD` only; any other method is a 405. Every
response, errors too, carries:

- `Content-Security-Policy: default-src 'none'; style-src 'sha256-...';
  img-src data:; base-uri 'none'; form-action 'none';
  frame-ancestors 'none'`: the page may use its one inline style element,
  whose hash is computed from the style built into the binary, and the
  empty `data:` icon that keeps a browser from asking for `/favicon.ico`,
  and nothing else;
- `X-Content-Type-Options: nosniff`, `Referrer-Policy: no-referrer`,
  `X-Frame-Options: DENY`, `Cross-Origin-Opener-Policy: same-origin` and
  `Cross-Origin-Resource-Policy: same-origin`.

Every value of the data file is escaped by `html/template`.

## Flags

| Flag | Default | What it is |
| --- | --- | --- |
| `-listen` | `:8080` | the address to listen on |
| `-config` | `/etc/start/start.yaml` | the data file |
| `-reload-interval` | `5s` | how often to read the data file again |
| `-version` | | print the version and exit |

start logs to stdout, a line at start, at each reload and at each error; it
logs no request.

## Image

The image is the static binary `/start` on
`gcr.io/distroless/static-debian12:nonroot`, run as `65532:65532`. It writes
nothing to disk, so it runs with a read-only root file system. A pod spec
for it:

```yaml
containers:
  - name: start
    image: ghcr.io/holos-run/start@sha256:<digest>
    ports:
      - name: http
        containerPort: 8080
    livenessProbe:
      httpGet: {path: /healthz, port: http}
    readinessProbe:
      httpGet: {path: /healthz, port: http}
    securityContext:
      runAsNonRoot: true
      readOnlyRootFilesystem: true
      allowPrivilegeEscalation: false
      capabilities: {drop: [ALL]}
      seccompProfile: {type: RuntimeDefault}
    volumeMounts:
      - name: config
        mountPath: /etc/start
        readOnly: true
volumes:
  - name: config
    configMap:
      name: start
```

Mount the ConfigMap as a directory, as above, not with `subPath`: the kubelet
does not update a `subPath` mount when the ConfigMap changes.

The page's footer names the version, which the build argument `VERSION` sets
(`-ldflags -X main.version`). The Release workflow sets it to the release
version; any other build says `dev`.

## Develop

```sh
go test ./...
go run . -config example.yaml -listen 127.0.0.1:8080
```

and open <http://127.0.0.1:8080/>. To build and check the image as CI does,
see AGENTS.md, Add an image.
