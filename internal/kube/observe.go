package kube

import (
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/your-username/node-benchmark/internal/gate"
)

func Observe(pod *corev1.Pod, containerName string) gate.Observation {
	for _, status := range pod.Status.InitContainerStatuses {
		if status.Name != containerName {
			continue
		}
		if terminated := status.State.Terminated; terminated != nil {
			return gate.Observation{Finished: true, ExitCode: int(terminated.ExitCode), Message: terminated.Message}
		}
		if failed := status.LastTerminationState.Terminated; failed != nil && failed.ExitCode != 0 {
			return gate.Observation{Finished: true, ExitCode: int(failed.ExitCode), Message: failed.Message}
		}
	}
	return gate.Observation{}
}

func OwnedByDaemonSet(pod *corev1.Pod) bool {
	owner := metav1.GetControllerOf(pod)
	return owner != nil && owner.Kind == "DaemonSet"
}

func HasTaint(node *corev1.Node, taintKey string) bool {
	for _, taint := range node.Spec.Taints {
		if taint.Key == taintKey {
			return true
		}
	}
	return false
}
