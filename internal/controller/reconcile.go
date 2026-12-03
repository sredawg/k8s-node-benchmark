package controller

import (
	"context"
	"fmt"
	"log/slog"
	"strconv"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"

	"github.com/your-username/node-benchmark/internal/gate"
	"github.com/your-username/node-benchmark/internal/kube"
)

type Reconciler struct {
	Client    kubernetes.Interface
	Namespace string
	Selector  string
	Container string
	TaintKey  string
	MinScore  int
	Log       *slog.Logger

	RejectedTaintKey string
	MaxRejected      int

	reported map[string]string
}

func (r *Reconciler) Reconcile(ctx context.Context) error {
	nodes, err := r.Client.CoreV1().Nodes().List(ctx, metav1.ListOptions{})
	if err != nil {
		return fmt.Errorf("list nodes: %w", err)
	}

	tainted := []string{}
	rejected := 0
	for i := range nodes.Items {
		if kube.HasTaint(&nodes.Items[i], r.TaintKey) {
			tainted = append(tainted, nodes.Items[i].Name)
		}
		if kube.HasTaint(&nodes.Items[i], r.RejectedTaintKey) {
			rejected++
		}
	}
	r.forgetAllExcept(tainted)
	if len(tainted) == 0 {
		return nil
	}

	pods, err := r.Client.CoreV1().Pods(r.Namespace).List(ctx, metav1.ListOptions{LabelSelector: r.Selector})
	if err != nil {
		return fmt.Errorf("list benchmark pods: %w", err)
	}
	podByNode := map[string]*corev1.Pod{}
	for i := range pods.Items {
		pod := &pods.Items[i]
		if kube.OwnedByDaemonSet(pod) {
			podByNode[pod.Spec.NodeName] = pod
		}
	}

	for _, nodeName := range tainted {
		decision := gate.Decision{Verdict: gate.Wait, Reason: "no benchmark pod on the node yet"}
		if pod, found := podByNode[nodeName]; found {
			decision = gate.Decide(kube.Observe(pod, r.Container), r.MinScore)
		}
		r.report(nodeName, decision)

		switch decision.Verdict {
		case gate.Pass:
			r.release(ctx, nodeName, decision.Score)
		case gate.Slow:
			if rejected >= r.MaxRejected {
				r.Log.Warn("accepted despite low score", "node", nodeName, "score", decision.Score, "minScore", r.MinScore, "rejected", rejected, "maxRejected", r.MaxRejected)
				r.release(ctx, nodeName, decision.Score)
				continue
			}
			if r.reject(ctx, nodeName, decision.Score) {
				rejected++
				r.Log.Warn("node rejected", "node", nodeName, "score", decision.Score, "minScore", r.MinScore, "rejected", rejected, "maxRejected", r.MaxRejected)
			}
		}
	}
	return nil
}

func (r *Reconciler) release(ctx context.Context, nodeName string, score int) {
	if err := kube.RemoveTaint(ctx, r.Client, nodeName, r.TaintKey); err != nil {
		r.Log.Error("removing taint failed", "node", nodeName, "error", err)
		return
	}
	r.Log.Info("taint removed", "node", nodeName, "score", score)
}

func (r *Reconciler) reject(ctx context.Context, nodeName string, score int) bool {
	rejectedTaint := corev1.Taint{Key: r.RejectedTaintKey, Value: strconv.Itoa(score), Effect: corev1.TaintEffectNoSchedule}
	if err := kube.ReplaceTaint(ctx, r.Client, nodeName, r.TaintKey, rejectedTaint); err != nil {
		r.Log.Error("rejecting node failed", "node", nodeName, "error", err)
		return false
	}
	return true
}

func (r *Reconciler) report(nodeName string, decision gate.Decision) {
	summary := string(decision.Verdict) + ": " + decision.Reason
	if r.reported[nodeName] == summary {
		return
	}
	if r.reported == nil {
		r.reported = map[string]string{}
	}
	r.reported[nodeName] = summary
	r.Log.Info("decision", "node", nodeName, "verdict", decision.Verdict, "score", decision.Score, "reason", decision.Reason)
}

func (r *Reconciler) forgetAllExcept(nodeNames []string) {
	kept := map[string]string{}
	for _, nodeName := range nodeNames {
		if summary, found := r.reported[nodeName]; found {
			kept[nodeName] = summary
		}
	}
	r.reported = kept
}
