package controller

import (
	"context"
	"io"
	"log/slog"
	"testing"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/client-go/kubernetes/fake"

	"github.com/your-username/node-benchmark/internal/kube"
)

const (
	taintKey         = "startup-taint.cluster-autoscaler.kubernetes.io/benchmark"
	rejectedTaintKey = "node-benchmark.example.com/rejected"
	namespace        = "node-benchmark"
)

func node(name string, tainted bool) *corev1.Node {
	n := &corev1.Node{ObjectMeta: metav1.ObjectMeta{Name: name}}
	if tainted {
		n.Spec.Taints = []corev1.Taint{{Key: taintKey, Effect: corev1.TaintEffectNoSchedule}}
	}
	return n
}

func benchmarkPod(nodeName, message string) *corev1.Pod {
	controller := true
	return &corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "benchmark-" + nodeName,
			Namespace: namespace,
			Labels:    map[string]string{"app": "benchmark"},
			OwnerReferences: []metav1.OwnerReference{
				{Kind: "DaemonSet", Name: "benchmark", Controller: &controller},
			},
		},
		Spec: corev1.PodSpec{NodeName: nodeName},
		Status: corev1.PodStatus{
			InitContainerStatuses: []corev1.ContainerStatus{
				{
					Name:  "benchmark",
					State: corev1.ContainerState{Terminated: &corev1.ContainerStateTerminated{Message: message}},
				},
			},
		},
	}
}

func crashedPod(nodeName string) *corev1.Pod {
	pod := benchmarkPod(nodeName, "")
	pod.Status.InitContainerStatuses[0].State.Terminated.ExitCode = 1
	return pod
}

func rejectedNode(name string) *corev1.Node {
	n := &corev1.Node{ObjectMeta: metav1.ObjectMeta{Name: name}}
	n.Spec.Taints = []corev1.Taint{{Key: rejectedTaintKey, Value: "400", Effect: corev1.TaintEffectNoSchedule}}
	return n
}

func TestReconcile(t *testing.T) {
	strayPod := benchmarkPod("node-a", `{"score":1500}`)
	strayPod.OwnerReferences = nil

	unlabelledPod := benchmarkPod("node-a", `{"score":1500}`)
	unlabelledPod.Labels = nil

	tests := []struct {
		name        string
		objects     []runtime.Object
		wantTainted bool
	}{
		{
			name:        "passing score removes the taint",
			objects:     []runtime.Object{node("node-a", true), benchmarkPod("node-a", `{"score":1500}`)},
			wantTainted: false,
		},
		{
			name:        "crashed benchmark keeps the taint",
			objects:     []runtime.Object{node("node-a", true), crashedPod("node-a")},
			wantTainted: true,
		},
		{
			name:        "no benchmark pod keeps the taint",
			objects:     []runtime.Object{node("node-a", true)},
			wantTainted: true,
		},
		{
			name:        "pod on another node does not count",
			objects:     []runtime.Object{node("node-a", true), benchmarkPod("node-b", `{"score":1500}`)},
			wantTainted: true,
		},
		{
			name:        "pod not owned by a DaemonSet is ignored",
			objects:     []runtime.Object{node("node-a", true), strayPod},
			wantTainted: true,
		},
		{
			name:        "pod without the selector labels is ignored",
			objects:     []runtime.Object{node("node-a", true), unlabelledPod},
			wantTainted: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			client := fake.NewClientset(tt.objects...)
			reconciler := &Reconciler{
				Client:    client,
				Namespace: namespace,
				Selector:  "app=benchmark",
				Container: "benchmark",
				TaintKey:  taintKey,
				MinScore:  1000,
				Log:       slog.New(slog.NewTextHandler(io.Discard, nil)),
			}

			if err := reconciler.Reconcile(context.Background()); err != nil {
				t.Fatalf("Reconcile: %v", err)
			}

			got, err := client.CoreV1().Nodes().Get(context.Background(), "node-a", metav1.GetOptions{})
			if err != nil {
				t.Fatalf("get node: %v", err)
			}
			if tainted := kube.HasTaint(got, taintKey); tainted != tt.wantTainted {
				t.Errorf("tainted = %v, want %v", tainted, tt.wantTainted)
			}
		})
	}
}

func TestReconcileLeavesUntaintedNodesAlone(t *testing.T) {
	client := fake.NewClientset(node("node-a", false), benchmarkPod("node-a", `{"score":1500}`))
	reconciler := &Reconciler{
		Client:    client,
		Namespace: namespace,
		Selector:  "app=benchmark",
		Container: "benchmark",
		TaintKey:  taintKey,
		Log:       slog.New(slog.NewTextHandler(io.Discard, nil)),
	}

	if err := reconciler.Reconcile(context.Background()); err != nil {
		t.Fatalf("Reconcile: %v", err)
	}

	for _, action := range client.Actions() {
		if action.GetVerb() != "list" {
			t.Errorf("unexpected %s on %s", action.GetVerb(), action.GetResource().Resource)
		}
	}
}

func TestReconcileSlowNodes(t *testing.T) {
	tests := []struct {
		name         string
		objects      []runtime.Object
		maxRejected  int
		wantRejected []string
		wantReleased []string
		wantWaiting  []string
	}{
		{
			name:         "slow node is rejected while the cap allows",
			objects:      []runtime.Object{node("node-a", true), benchmarkPod("node-a", `{"score":400}`)},
			maxRejected:  1,
			wantRejected: []string{"node-a"},
		},
		{
			name:         "cap of zero accepts a slow node",
			objects:      []runtime.Object{node("node-a", true), benchmarkPod("node-a", `{"score":400}`)},
			maxRejected:  0,
			wantReleased: []string{"node-a"},
		},
		{
			name: "slow node is accepted when the cap is already used",
			objects: []runtime.Object{
				rejectedNode("node-old"),
				node("node-a", true), benchmarkPod("node-a", `{"score":400}`),
			},
			maxRejected:  1,
			wantRejected: []string{"node-old"},
			wantReleased: []string{"node-a"},
		},
		{
			name: "cap is counted within one round",
			objects: []runtime.Object{
				node("node-a", true), benchmarkPod("node-a", `{"score":400}`),
				node("node-b", true), benchmarkPod("node-b", `{"score":300}`),
				node("node-c", true), benchmarkPod("node-c", `{"score":200}`),
			},
			maxRejected:  2,
			wantRejected: []string{"node-a", "node-b"},
			wantReleased: []string{"node-c"},
		},
		{
			name: "fast node passes next to a rejected one",
			objects: []runtime.Object{
				node("node-a", true), benchmarkPod("node-a", `{"score":400}`),
				node("node-b", true), benchmarkPod("node-b", `{"score":1500}`),
			},
			maxRejected:  1,
			wantRejected: []string{"node-a"},
			wantReleased: []string{"node-b"},
		},
		{
			name:        "crashed benchmark is neither rejected nor released",
			objects:     []runtime.Object{node("node-a", true), crashedPod("node-a")},
			maxRejected: 1,
			wantWaiting: []string{"node-a"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			client := fake.NewClientset(tt.objects...)
			reconciler := &Reconciler{
				Client:           client,
				Namespace:        namespace,
				Selector:         "app=benchmark",
				Container:        "benchmark",
				TaintKey:         taintKey,
				MinScore:         1000,
				RejectedTaintKey: rejectedTaintKey,
				MaxRejected:      tt.maxRejected,
				Log:              slog.New(slog.NewTextHandler(io.Discard, nil)),
			}

			if err := reconciler.Reconcile(context.Background()); err != nil {
				t.Fatalf("Reconcile: %v", err)
			}

			check := func(names []string, wantStartup, wantRejected bool) {
				for _, name := range names {
					got, err := client.CoreV1().Nodes().Get(context.Background(), name, metav1.GetOptions{})
					if err != nil {
						t.Fatalf("get node %s: %v", name, err)
					}
					if has := kube.HasTaint(got, taintKey); has != wantStartup {
						t.Errorf("%s: startup taint = %v, want %v", name, has, wantStartup)
					}
					if has := kube.HasTaint(got, rejectedTaintKey); has != wantRejected {
						t.Errorf("%s: rejected taint = %v, want %v", name, has, wantRejected)
					}
				}
			}
			check(tt.wantRejected, false, true)
			check(tt.wantReleased, false, false)
			check(tt.wantWaiting, true, false)
		})
	}
}

func TestReconcileRecordsTheScoreOnARejectedNode(t *testing.T) {
	client := fake.NewClientset(node("node-a", true), benchmarkPod("node-a", `{"score":400}`))
	reconciler := &Reconciler{
		Client:           client,
		Namespace:        namespace,
		Selector:         "app=benchmark",
		Container:        "benchmark",
		TaintKey:         taintKey,
		MinScore:         1000,
		RejectedTaintKey: rejectedTaintKey,
		MaxRejected:      1,
		Log:              slog.New(slog.NewTextHandler(io.Discard, nil)),
	}

	if err := reconciler.Reconcile(context.Background()); err != nil {
		t.Fatalf("Reconcile: %v", err)
	}

	got, err := client.CoreV1().Nodes().Get(context.Background(), "node-a", metav1.GetOptions{})
	if err != nil {
		t.Fatalf("get node: %v", err)
	}
	want := corev1.Taint{Key: rejectedTaintKey, Value: "400", Effect: corev1.TaintEffectNoSchedule}
	if len(got.Spec.Taints) != 1 || got.Spec.Taints[0] != want {
		t.Errorf("taints = %+v, want only %+v", got.Spec.Taints, want)
	}
}
