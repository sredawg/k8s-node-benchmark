# node-benchmark

**Benchmark the CPU of every new Kubernetes node before it gets workloads, and keep the slow ones out.**

## Why

Cloud VMs of the same type don't always perform the same. On Hetzner Cloud we regularly got servers whose CPU was 2–3× slower than the usual baseline for their type. Kubernetes can't tell the difference: the node reports `Ready`, so pods land on it. When one of those slipped into our CI node pool, test pipelines took several times longer than normal, and nothing pointed at the node as the cause.

node-benchmark turns CPU performance into an admission check. A new node is held back until a short benchmark shows it is fast enough. A node that is too slow never receives workloads and gets replaced.

## How it works

1. **Nodes join tainted.** Your node pool registers new nodes with the taint `startup-taint.cluster-autoscaler.kubernetes.io/benchmark:NoSchedule`. Cluster Autoscaler treats taints with this prefix as temporary, so while the benchmark runs it counts the node as capacity that is about to be ready and doesn't add more nodes.
2. **Each node is benchmarked once.** A DaemonSet that tolerates the taint runs `sysbench cpu` on all cores (30 s by default) in an init container and writes the score, in events per second, to the container's termination message. The pod then idles on a `pause` container, so the benchmark doesn't run again.
3. **The controller decides.** A small controller checks the tainted nodes every few seconds and reads each score:
   - **Pass** (`score >= minScore`): it removes the startup taint and the node starts taking pods.
   - **Slow** (`score < minScore`): it replaces the startup taint with `node-benchmark.example.com/rejected=<score>:NoSchedule`. Nothing can schedule there, so Cluster Autoscaler brings up another node for the pending pods and later scales the empty rejected node down.
   - **Failed** (the benchmark crashed or produced no score): the node stays tainted and the reason is logged. The kubelet retries the init container, and the controller reads the new result.
4. **A cap on rejections.** `maxRejected` limits how many rejected nodes may exist at once. Past that limit, slow nodes are accepted with a warning. If the provider is slow everywhere, your jobs run slower instead of staying pending.

Every decision is logged as JSON with the node name, verdict and score, which also gives you a record of the VM performance you are actually getting.

## Requirements

- New nodes must register with the startup taint, set in your node group or autoscaler config, or with kubelet's `--register-with-taints`.
- Cluster Autoscaler, if you want rejected nodes replaced automatically. Without it the check still works, but rejected nodes stay until you remove them.
- RBAC for the controller's service account (`<release>-controller`): `get`, `list` and `update` on nodes, and `list` on pods in the release namespace. The chart creates the service account but not the role binding.

## Install

Build and push the two images. The chart pulls them from `<image.repository>/benchmark` and `<image.repository>/controller`:

```sh
REPO=registry.example.com/node-benchmark
TAG=0.1.0
docker build --target benchmark  -t "$REPO/benchmark:$TAG"  .
docker build --target controller -t "$REPO/controller:$TAG" .
docker push "$REPO/benchmark:$TAG"
docker push "$REPO/controller:$TAG"
```

Install the chart:

```sh
helm upgrade --install node-benchmark ./chart \
  --namespace node-benchmark --create-namespace \
  --set image.repository="$REPO" \
  --set image.tag="$TAG"
```

[`examples/values-hetzner.yaml`](examples/values-hetzner.yaml) shows a full set of values for one Hetzner node pool.

With the default values (`minScore: 0`, `maxRejected: 0`) it **only measures**: every node passes and its score is logged. Start this way, collect some scores, then turn on rejection.

## Choosing a threshold

The score is the total for all cores, so it grows with the vCPU count. Choose a threshold for each server type, and limit the DaemonSet to that pool with `benchmark.nodeSelector`.

1. Run in measure-only mode for a while and read the scores from the controller logs:
   ```sh
   kubectl -n node-benchmark logs deploy/node-benchmark-controller | grep '"msg":"decision"'
   ```
2. Set `minScore` well below what healthy nodes score and well above what the slow ones score. A 2–3× slowdown leaves a wide gap between the two.
3. Set `maxRejected` to the number of extra nodes you are willing to pay for while replacements come up.

## Configuration

| Value | Default | Description |
|---|---|---|
| `minScore` | `0` | Lowest passing score. `0` accepts every node that produced a score. |
| `maxRejected` | `0` | Maximum number of rejected nodes at once. Past it, slow nodes are accepted. `0` never rejects. |
| `taintKey` | `startup-taint.cluster-autoscaler.kubernetes.io/benchmark` | Startup taint that holds new nodes back. Removed when a node passes. |
| `rejectedTaintKey` | `node-benchmark.example.com/rejected` | Taint put on rejected nodes. Its value is the score. |
| `benchmark.durationSeconds` | `30` | How long sysbench runs. |
| `benchmark.nodeSelector` | `{}` | Which nodes get benchmarked. |
| `benchmark.tolerations` | `[]` | Extra tolerations for other taints those nodes carry. |
| `controller.interval` | `5s` | Pause between checks. |
| `image.repository` | | Registry path of the two images. |
| `image.tag` | chart `appVersion` | Image tag. |

## Development

```sh
go vet ./...
go test ./...
```
