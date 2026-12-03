package kube

import (
	"testing"

	corev1 "k8s.io/api/core/v1"

	"github.com/your-username/node-benchmark/internal/gate"
)

func podWithStatus(status corev1.ContainerStatus) *corev1.Pod {
	status.Name = "benchmark"
	return &corev1.Pod{Status: corev1.PodStatus{InitContainerStatuses: []corev1.ContainerStatus{status}}}
}

func TestObserve(t *testing.T) {
	finished := &corev1.ContainerStateTerminated{ExitCode: 0, Message: `{"score":1500}`}
	crashed := &corev1.ContainerStateTerminated{ExitCode: 1}

	tests := []struct {
		name string
		pod  *corev1.Pod
		want gate.Observation
	}{
		{
			name: "no status yet",
			pod:  &corev1.Pod{},
			want: gate.Observation{},
		},
		{
			name: "still running",
			pod:  podWithStatus(corev1.ContainerStatus{State: corev1.ContainerState{Running: &corev1.ContainerStateRunning{}}}),
			want: gate.Observation{},
		},
		{
			name: "finished",
			pod:  podWithStatus(corev1.ContainerStatus{State: corev1.ContainerState{Terminated: finished}}),
			want: gate.Observation{Finished: true, Message: `{"score":1500}`},
		},
		{
			name: "crashed and waiting for a retry",
			pod: podWithStatus(corev1.ContainerStatus{
				State:                corev1.ContainerState{Waiting: &corev1.ContainerStateWaiting{Reason: "CrashLoopBackOff"}},
				LastTerminationState: corev1.ContainerState{Terminated: crashed},
			}),
			want: gate.Observation{Finished: true, ExitCode: 1},
		},
		{
			name: "re-running after an earlier success",
			pod: podWithStatus(corev1.ContainerStatus{
				State:                corev1.ContainerState{Running: &corev1.ContainerStateRunning{}},
				LastTerminationState: corev1.ContainerState{Terminated: finished},
			}),
			want: gate.Observation{},
		},
		{
			name: "another container's status is ignored",
			pod: &corev1.Pod{Status: corev1.PodStatus{InitContainerStatuses: []corev1.ContainerStatus{
				{Name: "other", State: corev1.ContainerState{Terminated: finished}},
			}}},
			want: gate.Observation{},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := Observe(tt.pod, "benchmark"); got != tt.want {
				t.Errorf("Observe = %+v, want %+v", got, tt.want)
			}
		})
	}
}
