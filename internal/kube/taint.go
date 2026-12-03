package kube

import (
	"context"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"
)

func RemoveTaint(ctx context.Context, client kubernetes.Interface, nodeName, taintKey string) error {
	node, err := client.CoreV1().Nodes().Get(ctx, nodeName, metav1.GetOptions{})
	if err != nil {
		return err
	}

	kept := []corev1.Taint{}
	for _, taint := range node.Spec.Taints {
		if taint.Key != taintKey {
			kept = append(kept, taint)
		}
	}
	if len(kept) == len(node.Spec.Taints) {
		return nil
	}

	node.Spec.Taints = kept
	_, err = client.CoreV1().Nodes().Update(ctx, node, metav1.UpdateOptions{})
	return err
}

func ReplaceTaint(ctx context.Context, client kubernetes.Interface, nodeName, oldKey string, replacement corev1.Taint) error {
	node, err := client.CoreV1().Nodes().Get(ctx, nodeName, metav1.GetOptions{})
	if err != nil {
		return err
	}

	kept := []corev1.Taint{}
	for _, taint := range node.Spec.Taints {
		if taint.Key != oldKey && taint.Key != replacement.Key {
			kept = append(kept, taint)
		}
	}

	node.Spec.Taints = append(kept, replacement)
	_, err = client.CoreV1().Nodes().Update(ctx, node, metav1.UpdateOptions{})
	return err
}
