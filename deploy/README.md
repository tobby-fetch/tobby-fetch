<!--
SPDX-License-Identifier: GPL-3.0-only
Copyright © 2026 infraBuilder SASU and contributors
-->

# Reference deployment

Two ways to run a Tobby instance on Kubernetes, both producing the same
pod:

| Path | What it is |
| --- | --- |
| [`charts/tobby/`](charts/tobby/) | The Helm chart. Parameterised, documented values, the supported path. |
| [`manifests/`](manifests/) | The same deployment written out as plain YAML, for clusters that do not run Helm. |

Both give you a non-root container on a read-only root filesystem with
every Linux capability dropped, `/healthz` and `/readyz` wired as probes,
OpenMetrics on `/metrics`, and — the part that is easy to get wrong —
**two separate volumes**, one for the transportable store and one for the
instance state.

---

## The one thing to get right: store and state are not the same volume

Tobby writes to two directories, and conflating them is the mistake this
deployment is shaped to prevent.

**The store** (`storage.root`, `/var/lib/tobby/store`) holds artifacts,
recipes and operation logs. It is self-contained and relocatable: in mirror
mode this directory *is* the thing that physically crosses the air gap.
It is large, and everything in it can be fetched again.

**The state** (`state.root`, `/var/lib/tobby/state`) holds the instance's
identity: accounts, tokens, and the secrets that follow them. It is small,
and nothing recreates it.

Two consequences, and they are not stylistic:

- **The state directory is the backup target.** Losing the store costs
  bandwidth and time. Losing the state costs every account and token of
  the instance.
- **The state directory must never live on the store volume.** Secrets do
  not travel on transportable media. Tobby enforces this: it refuses to
  start when one root is nested inside the other, and the chart refuses to
  render when both mount paths are equal.

### Volume roots Tobby does not own

The root of a freshly formatted block volume (Ceph RBD, EBS, Longhorn —
any ext4 or xfs PersistentVolume) belongs to `root`. `fsGroup: 65532`
changes its group and makes it group-writable (`0:65532 drwxrwsr-x`); it
does not change its owner, and only the owner may `chmod` a directory.
Tobby therefore uses such a state root as found instead of narrowing it
to `0700`, and logs one warning at start naming the directory, its owner,
its mode and the remedy:

```json
{"level":"WARN","msg":"secret directory not owned by this process, used as found","path":"/var/lib/tobby/state","owner_uid":0,"owner_gid":65532,"mode":"2775","process_uid":65532,...}
```

Nothing is weakened inside it: `accounts.yaml` and the TLS key are still
written `0600`, and the directories Tobby creates there (`tls/`, the
scanner and download work directories) are still `0700`. What Tobby
refuses, at start and in `tobby user add`, is a root **every account of
the host may write into** (an `o+w` bit, sticky or not): there a secret
could be replaced from outside the pod.

The warning is harmless with the shipped security context. To silence it,
give the root to the instance's uid once (an init container running as
root with `chown 65532:65532` and `chmod 0700` on the mount point), or
keep the state on a dedicated volume mounted with `fsGroup` as the chart
does. The store needs nothing of the kind: Tobby never narrows the store
root, it only needs to write into it, which `fsGroup` grants.

Registry credentials follow the same rule — they are a separate
`kubernetes.io/dockerconfigjson` Secret (FR-004), mounted read-only, never
written into the configuration file and never inside the store.

---

## Installing with Helm

Every release publishes this chart as an OCI artifact, signed with cosign
like the image:

```sh
helm install tobby oci://ghcr.io/tobby-fetch/charts/tobby --version 0.7.0 \
  --namespace tobby --create-namespace \
  --set config.mode=passthrough
```

The chart version is the Tobby version — chart `0.6.0` deploys image
`v0.6.0` — so pin `--version`. Verify before installing:

```sh
cosign verify ghcr.io/tobby-fetch/charts/tobby:0.7.0 \
  --certificate-oidc-issuer https://token.actions.githubusercontent.com \
  --certificate-identity-regexp '^https://github.com/tobby-fetch/tobby-fetch/'
```

Behind an air gap, carry the chart and its image in with Tobby itself
(two ingredients of one recipe) and install from the zone registry. From
this checkout, `./deploy/charts/tobby` is the same chart — use it to try a
change, not to deploy a release.

### Required values

| Value | Why |
| --- | --- |
| `config.mode` | `passthrough` or `mirror`. Tobby itself has no default here — an instance must state what it is (FR-001). The chart ships `passthrough` so that a bare `helm template` renders, but set it explicitly: it is the single most consequential thing about an instance, and it should not be inherited from a values file nobody read. Emptying it makes the chart fail to render rather than guess. |

Everything else has a working default, but four are worth setting
deliberately before the first real deployment:

| Value | Default | Set it when |
| --- | --- | --- |
| `persistence.storage.size` | `100Gi` | Almost always. Sized for the content you intend to carry. |
| `persistence.storage.storageClassName` | cluster default | The store wants capacity and the state wants durability; they are rarely the same class. |
| `config.retriever.source` | `""` | You have a desired-state document to consume (FR-010). |
| `registryCredentials` | disabled | The registries you read from or write to need authentication. |

### Registry credentials

Either hand the chart a Secret you already manage:

```sh
kubectl -n tobby create secret docker-registry tobby-registry-credentials \
  --docker-server=registry.example.com \
  --docker-username=tobby \
  --docker-password="$(cat ./token)"

helm upgrade tobby oci://ghcr.io/tobby-fetch/charts/tobby --version 0.7.0 \
  --namespace tobby --reuse-values \
  --set registryCredentials.enabled=true \
  --set registryCredentials.existingSecret=tobby-registry-credentials
```

…or let it render one from `registryCredentials.dockerconfigjson`. Prefer
the first: a value passed to Helm ends up in the release Secret.

Entries are looked up by **the host actually contacted**. With
`config.registries.substitutions` in play, that is the substitute
registry, not the nominal one.

### Configuration layers

The chart drives all three layers Tobby reads, lowest precedence first
(FR-003):

| Chart value | Becomes | Precedence |
| --- | --- | --- |
| `config` | `/etc/tobby/config.yaml`, mounted from a Secret | lowest |
| `env` | `TOBBY_*` environment variables | middle |
| `extraArgs` | flags appended after `serve` | highest |

Use `config` for everything that is not a per-environment override. The
keys mirror Tobby's own configuration structure exactly, so the output of
`tobby config dump` can be pasted in once `storage.root`, `state.root`,
`server.addr` and `registries.credentialsFile` are removed.

Four keys are owned by the chart, because the pod spec depends on them
too. Setting one yourself makes the chart fail with a message naming the
value to use instead. `registries.credentialsFile` is owned only while the
registry-credentials Secret is wired (`registryCredentials.existingSecret`,
or `registryCredentials.enabled` with `dockerconfigjson`): set it then and
the chart refuses, so use `registryCredentials.*`. While that feature is off
the chart manages no such file, and a value of yours (a file you mount
through `extraVolumes`) is kept.

| Chart-owned key | Derived from |
| --- | --- |
| `storage.root` | `persistence.storage.mountPath` |
| `state.root` | `persistence.state.mountPath` |
| `server.addr` | `containerPort` |
| `registries.credentialsFile` | the registry-credentials mount (while enabled) |

### Optional pieces

| Value | Default | Notes |
| --- | --- | --- |
| `ingress.enabled` | `false` | Exposes the UI, the API **and** the embedded registry — see the caveat below. |
| `metrics.serviceMonitor.enabled` | `false` | Needs the Prometheus Operator CRDs. |
| `metrics.podAnnotations` | `false` | Annotation-based scrape discovery instead. |
| `serviceAccount.create` | `true` | No RBAC is attached and no token is projected: Tobby never calls the Kubernetes API. |

Reviewing what you are about to install:

```sh
helm template tobby oci://ghcr.io/tobby-fetch/charts/tobby --version 0.7.0 --set config.mode=passthrough
```

---

## Installing from the raw manifests

The files in `manifests/` are numbered in apply order and all target a
`tobby` namespace they create themselves.

```sh
kubectl apply -f ./deploy/manifests/
```

Before applying, edit two files:

1. **`20-secret-config.yaml`** — set `mode`, and `retriever.source` if you
   have one. If you skip the credentials Secret, comment out
   `registries.credentialsFile` as well.
2. **`21-secret-registry-credentials.yaml`** — the shipped payload is an
   empty credential set (`{"auths":{}}`), which is valid and grants
   nothing. Replace it, or produce the Secret with
   `kubectl create secret docker-registry`, or delete the file and let
   external-secrets manage it.

The `30-persistentvolumeclaims.yaml` claims use the cluster's default
StorageClass and request 100Gi for the store and 20Gi for the state.
Adjust both before the first synchronization.

The namespace manifest enforces the **restricted** Pod Security Standard.
That is not decoration: it means a later edit weakening the pod's security
context is rejected by the API server rather than silently accepted.

---

## Creating the first account

Authentication is on by default, and Tobby refuses to serve until the
state directory holds at least one account (`TBY-AUTH-001`). A brand-new
install therefore sits in `CrashLoopBackOff` until you create the
administrator — which is the intended behaviour: no surface is ever
exposed open.

The account lives in the state volume, not in the release, so this is done
once per instance. The published image ships no shell, and
`tobby user add` reads the password from a terminal or from standard
input, so the practical route is an interactive pod that mounts the state
claim:

```sh
kubectl -n tobby scale deploy/tobby --replicas=0

kubectl -n tobby run tobby-bootstrap --rm -it --restart=Never \
  --image=ghcr.io/tobby-fetch/tobby-fetch:v0.7.0 \
  --overrides='{
    "spec": {
      "securityContext": {
        "runAsNonRoot": true, "runAsUser": 65532, "runAsGroup": 65532,
        "fsGroup": 65532, "seccompProfile": {"type": "RuntimeDefault"}
      },
      "containers": [{
        "name": "tobby-bootstrap",
        "image": "ghcr.io/tobby-fetch/tobby-fetch:v0.7.0",
        "stdin": true, "tty": true,
        "args": ["user", "add", "admin", "--state-root", "/var/lib/tobby/state"],
        "securityContext": {
          "allowPrivilegeEscalation": false,
          "readOnlyRootFilesystem": true,
          "capabilities": {"drop": ["ALL"]},
          "seccompProfile": {"type": "RuntimeDefault"}
        },
        "volumeMounts": [{"name": "state", "mountPath": "/var/lib/tobby/state"}]
      }],
      "volumes": [{"name": "state", "persistentVolumeClaim": {"claimName": "tobby-state"}}]
    }
  }'

kubectl -n tobby scale deploy/tobby --replicas=1
```

The first account of an instance is always `admin`; the tool computes the
password hash itself, so a hash is never written by hand.

Scaling to zero first is required with `ReadWriteOnce` claims: two pods
cannot mount the state volume at the same time.

If you would rather not do this at all, `config.auth.disabled: true`
starts an instance with every surface open and a permanent warning banner
in the UI (FR-075). It is an explicit, auditable opt-in — never leave it
on.

---

## Exposing the instance

The UI, the API and the embedded OCI registry share one listener, so
whatever exposes the instance exposes all three.

For a look around, a port-forward is enough:

```sh
kubectl -n tobby port-forward svc/tobby 8080:8080
```

For real exposure through an Ingress, set the controller's limits
explicitly. An OCI registry pushes multi-hundred-megabyte blobs, and a
controller with a default body-size cap or a short read timeout fails
those pushes in ways that look like network flakiness:

```yaml
ingress:
  enabled: true
  className: nginx
  annotations:
    nginx.ingress.kubernetes.io/proxy-body-size: "0"
    nginx.ingress.kubernetes.io/proxy-read-timeout: "600"
    nginx.ingress.kubernetes.io/proxy-send-timeout: "600"
  hosts:
    - host: tobby.example.com
      paths:
        - path: /
          pathType: Prefix
  tls:
    - secretName: tobby-tls
      hosts: [tobby.example.com]
```

Clients authenticate the standard way — `docker login`, `helm registry
login`, `oras login` — against the same accounts as the UI.

### Serving TLS from the instance itself

An Ingress terminating TLS covers the common case, and then the instance
keeps serving in the clear behind it. When nothing terminates in front —
a bare-host deployment, a zone where the hop to the pod also has to be
encrypted — the instance presents its own certificate (FR-082):

```yaml
config:
  server:
    tls:
      certFile: /etc/tobby-tls/tls.crt
      keyFile: /etc/tobby-tls/tls.key
```

Mount the pair through `extraVolumes`. The files are re-read when they
change, so cert-manager rotating a Secret in place is picked up on the
next handshake without a restart. With the Helm chart the
probes switch to `scheme: HTTPS` by themselves (and the ServiceMonitor to
`https`); with the raw manifests, add `scheme: HTTPS` to the three probes in
`40-deployment.yaml` in the same change — one listener carries the probes too.

With `enabled: true` and no pair, Tobby generates a self-signed
certificate and logs its SHA-256 fingerprint at startup:

```
{"level":"info","msg":"serving TLS","self_signed":true,
 "fingerprint_sha256":"A1:B2:…","requirement":"FR-082"}
```

Compare that value against what your client saw before trusting it. The
generated pair is persisted under `state.root/tls/`, so the fingerprint
survives a restart — an operator who distributed it stays right.

---

## Reaching the outside world through a proxy

In a segmented zone, direct egress is usually dropped rather than
refused, which means a misconfigured instance does not fail — it hangs on
every fetch until the deadline. Tobby has one outbound transport, shared
by every path that leaves the pod (recipe engine, unit import, Helm chart
repositories, the retriever document, trust roots fetched by URL,
publication), and it is configured once:

```yaml
config:
  network:
    proxy:
      url: http://proxy.example.com:3128
      noProxy:
        - .internal.example.com
        - 10.0.0.0/8
      username: tobby
    tls:
      caFiles:
        - /etc/tobby-ca/internal-root.pem
```

The proxy password never goes in the file or in Helm values — Helm keeps
rendered values in the release Secret. Pass it as an environment
variable from a Secret you already manage:

```yaml
env:
  - name: TOBBY_NETWORK_PROXY_PASSWORD
    valueFrom:
      secretKeyRef: {name: tobby-proxy, key: password}
```

It is redacted in every log record and in `tobby config dump` regardless
of how it arrives; the redaction is a property of the type that holds it,
not of the code that prints it.

`network.tls.caFiles` is how a registry behind an internal PKI becomes
reachable — it adds authorities, it does not weaken the check. There is
no setting anywhere in Tobby that disables certificate verification. The
neighbouring `registries.insecure` answers a different question ("this
host speaks plain HTTP"), stays per-host and explicit, and is not needed
once the authority is configured.

---

## Probes, metrics, shutdown

| Path | Role |
| --- | --- |
| `/healthz` | Liveness. Answers as soon as the listener is up: the process is alive, not necessarily useful. |
| `/readyz` | Readiness. 503 until the store and the configuration are usable, and 503 again during the shutdown drain. |
| `/metrics` | OpenMetrics. Unauthenticated, like the probes. |

Opening a large store takes time, so the deployment uses a startup probe
(30 × 5s) rather than a lax liveness threshold: the instance gets time to
come up without a hung process surviving for minutes afterwards.

On `SIGTERM`, Tobby stops accepting new work and gives in-flight transfers
`config.shutdown.gracePeriod` to finish or checkpoint.
`terminationGracePeriodSeconds` must stay above it — the defaults are 30s
and 60s. Raise both together, or the kubelet kills the process
mid-checkpoint.

### Alert rules and a dashboard

The chart can ship the supervision kit (R-11), both **off by default**:

| Value | Renders |
| --- | --- |
| `alerting.prometheusRule.enabled` | A `PrometheusRule` (needs the Prometheus Operator CRDs). Put the labels your `ruleSelector` asks for under `alerting.prometheusRule.labels`. |
| `alerting.rulesFile.enabled` | The same rules as a plain Prometheus rules file in a ConfigMap, key `tobby-alerts.rules.yaml`. At default thresholds the file is also kept here: [`charts/tobby/files/tobby-alerts.rules.yaml`](charts/tobby/files/tobby-alerts.rules.yaml), generated from the chart by `tools/chart-alert-rules.sh`. |
| `dashboard.enabled` | A ConfigMap carrying an example Grafana dashboard, with the label the Grafana sidecar watches. |

The bounds are `alerting.thresholds.*` (repeated sync failures, the age of the
last success, saturation, store occupancy, the vulnerability database and
scanner, certificate expiry, the clock). A mirror instance synchronizes when an
operator says so: set `alerting.thresholds.syncMaxAgeSeconds` to `0` there.
Every expression names only families of `metrics-reference.json`, the metrics
reference each release publishes signed beside `openapi.yaml`, and a test holds
the chart to it; the rules have `promtool` unit tests
(`charts/tobby/tests/tobby-alerts_test.yaml`). More in the
[documentation](https://tobbyfetch.dev/docs/passthrough/monitoring/).

---

## Verifying the image

The published image carries SLSA Build L3 provenance and a cosign
signature, both made against the **digest**. Pin it in production
(`image.digest` in the chart) and verify before you deploy:

```sh
cosign verify ghcr.io/tobby-fetch/tobby-fetch@sha256:... \
  --certificate-oidc-issuer https://token.actions.githubusercontent.com \
  --certificate-identity-regexp '^https://github.com/tobby-fetch/tobby-fetch/'
```

Full guide: [`docs/release-verification.md`](../docs/release-verification.md).

---

## Upgrading

```sh
helm upgrade tobby oci://ghcr.io/tobby-fetch/charts/tobby --version <new version> \
  --namespace tobby --reuse-values
```

The chart version selects the image. If an earlier upgrade set
`image.tag`, `--reuse-values` keeps it and the image does not move —
clear it with `--set image.tag=`.

The deployment strategy is `Recreate` with a single replica: the old pod
releases the volumes before the new one starts, so there are never two
writers on the same store. Expect a short outage on every upgrade — that
is the trade the store's consistency is worth.

Both PersistentVolumeClaims carry `helm.sh/resource-policy: keep`, so
`helm uninstall` leaves them behind. Removing them is a deliberate,
manual act.
