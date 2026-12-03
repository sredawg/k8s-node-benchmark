package kube

import (
	"context"
	"testing"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes/fake"
)

const benchmarkTaint = "startup-taint.cluster-autoscaler.kubernetes.io/benchmark"

func nodeWithTaints(name string, keys ...string) *corev1.Node {
	node := &corev1.Node{ObjectMeta: metav1.ObjectMeta{Name: name}}
	for _, key := range keys {
		node.Spec.Taints = append(node.Spec.Taints, corev1.Taint{Key: key, Effect: corev1.TaintEffectNoSchedule})
	}
	return node
}

func taintKeys(t *testing.T, client *fake.Clientset, nodeName string) []string {
	t.Helper()
	node, err := client.CoreV1().Nodes().Get(context.Background(), nodeName, metav1.GetOptions{})
	if err != nil {
		t.Fatalf("get node: %v", err)
	}
	keys := []string{}
	for _, taint := range node.Spec.Taints {
		keys = append(keys, taint.Key)
	}
	return keys
}

func TestRemoveTaintKeepsOtherTaints(t *testing.T) {
	client := fake.NewClientset(nodeWithTaints("node-a", "node-role.kubernetes.io/pool", benchmarkTaint))

	if err := RemoveTaint(context.Background(), client, "node-a", benchmarkTaint); err != nil {
		t.Fatalf("RemoveTaint: %v", err)
	}

	got := taintKeys(t, client, "node-a")
	if len(got) != 1 || got[0] != "node-role.kubernetes.io/pool" {
		t.Errorf("taints = %v, want only the pool taint", got)
	}
}

func TestRemoveTaintWhenAlreadyGone(t *testing.T) {
	client := fake.NewClientset(nodeWithTaints("node-a", "node-role.kubernetes.io/pool"))

	if err := RemoveTaint(context.Background(), client, "node-a", benchmarkTaint); err != nil {
		t.Fatalf("RemoveTaint: %v", err)
	}

	for _, action := range client.Actions() {
		if action.GetVerb() == "update" {
			t.Errorf("node was updated although the taint was already gone")
		}
	}
}

func TestRemoveTaintUnknownNode(t *testing.T) {
	client := fake.NewClientset()

	if err := RemoveTaint(context.Background(), client, "missing", benchmarkTaint); err == nil {
		t.Errorf("expected an error for a node that does not exist")
	}
}

func TestReplaceTaintSwapsOnlyTheOldTaint(t *testing.T) {
	client := fake.NewClientset(nodeWithTaints("node-a", "node-role.kubernetes.io/pool", benchmarkTaint))
	rejected := corev1.Taint{Key: "node-benchmark.example.com/rejected", Value: "400", Effect: corev1.TaintEffectNoSchedule}

	if err := ReplaceTaint(context.Background(), client, "node-a", benchmarkTaint, rejected); err != nil {
		t.Fatalf("ReplaceTaint: %v", err)
	}

	got := taintKeys(t, client, "node-a")
	want := []string{"node-role.kubernetes.io/pool", "node-benchmark.example.com/rejected"}
	if len(got) != len(want) || got[0] != want[0] || got[1] != want[1] {
		t.Errorf("taints = %v, want %v", got, want)
	}

	node, err := client.CoreV1().Nodes().Get(context.Background(), "node-a", metav1.GetOptions{})
	if err != nil {
		t.Fatalf("get node: %v", err)
	}
	if last := node.Spec.Taints[len(node.Spec.Taints)-1]; last != rejected {
		t.Errorf("replacement taint = %+v, want %+v", last, rejected)
	}
}

func TestReplaceTaintDoesNotDuplicateTheReplacement(t *testing.T) {
	client := fake.NewClientset(nodeWithTaints("node-a", benchmarkTaint, "node-benchmark.example.com/rejected"))
	rejected := corev1.Taint{Key: "node-benchmark.example.com/rejected", Value: "400", Effect: corev1.TaintEffectNoSchedule}

	if err := ReplaceTaint(context.Background(), client, "node-a", benchmarkTaint, rejected); err != nil {
		t.Fatalf("ReplaceTaint: %v", err)
	}

	if got := taintKeys(t, client, "node-a"); len(got) != 1 || got[0] != rejected.Key {
		t.Errorf("taints = %v, want only the rejected taint", got)
	}
}

func TestReplaceTaintUnknownNode(t *testing.T) {
	client := fake.NewClientset()
	rejected := corev1.Taint{Key: "node-benchmark.example.com/rejected", Effect: corev1.TaintEffectNoSchedule}

	if err := ReplaceTaint(context.Background(), client, "missing", benchmarkTaint, rejected); err == nil {
		t.Errorf("expected an error for a node that does not exist")
	}
}
