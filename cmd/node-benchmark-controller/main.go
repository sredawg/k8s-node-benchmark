package main

import (
	"context"
	"flag"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/rest"
	"k8s.io/client-go/tools/clientcmd"

	"github.com/your-username/node-benchmark/internal/controller"
)

func main() {
	kubeconfig := flag.String("kubeconfig", "", "path to a kubeconfig file; empty uses the in-cluster service account")
	namespace := flag.String("namespace", "node-benchmark", "namespace of the benchmark pods")
	selector := flag.String("selector", "app.kubernetes.io/name=node-benchmark,app.kubernetes.io/component=benchmark", "label selector of the benchmark pods")
	container := flag.String("container", "benchmark", "name of the init container that runs the benchmark")
	taintKey := flag.String("taint-key", "startup-taint.cluster-autoscaler.kubernetes.io/benchmark", "taint removed from a node once it passes")
	minScore := flag.Int("min-score", 0, "lowest score that passes; 0 accepts every measured node")
	rejectedTaintKey := flag.String("rejected-taint-key", "node-benchmark.example.com/rejected", "taint that replaces the startup taint on a rejected node")
	maxRejected := flag.Int("max-rejected", 0, "how many rejected nodes may exist at once; past it, slow nodes are accepted; 0 never rejects")
	interval := flag.Duration("interval", 5*time.Second, "pause between checks")
	flag.Parse()

	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))

	config, err := loadConfig(*kubeconfig)
	if err != nil {
		logger.Error("loading cluster configuration failed", "error", err)
		os.Exit(1)
	}
	client, err := kubernetes.NewForConfig(config)
	if err != nil {
		logger.Error("creating cluster client failed", "error", err)
		os.Exit(1)
	}

	reconciler := &controller.Reconciler{
		Client:    client,
		Namespace: *namespace,
		Selector:  *selector,
		Container: *container,
		TaintKey:  *taintKey,
		MinScore:  *minScore,
		Log:       logger,

		RejectedTaintKey: *rejectedTaintKey,
		MaxRejected:      *maxRejected,
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	logger.Info("started", "namespace", *namespace, "selector", *selector, "taintKey", *taintKey, "minScore", *minScore, "rejectedTaintKey", *rejectedTaintKey, "maxRejected", *maxRejected, "interval", interval.String())

	ticker := time.NewTicker(*interval)
	defer ticker.Stop()
	for {
		if err := reconciler.Reconcile(ctx); err != nil && ctx.Err() == nil {
			logger.Error("check failed", "error", err)
		}
		select {
		case <-ctx.Done():
			logger.Info("stopped")
			return
		case <-ticker.C:
		}
	}
}

func loadConfig(kubeconfig string) (*rest.Config, error) {
	if kubeconfig == "" {
		return rest.InClusterConfig()
	}
	return clientcmd.BuildConfigFromFlags("", kubeconfig)
}
