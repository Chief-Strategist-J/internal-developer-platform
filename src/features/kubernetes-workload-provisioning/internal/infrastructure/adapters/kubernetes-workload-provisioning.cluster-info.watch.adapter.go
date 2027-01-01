/*
ALGORITHM & ARCHITECTURE BLUEPRINT: CLUSTER WATCH ADAPTER (V.3 role 11)

 1. Role:
    - Kubernetes watch=true on pods and events, one watch per namespace, merged into one ordered emit.
 2. Invariants:
    - emit is never called concurrently. Ends when the context ends, emit fails or the API server closes a watch.
    - Zero inline comments below this header.
*/
package adapters

import (
	"context"
	"golang.org/x/sync/errgroup"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/watch"

	"internal-developer-platform/src/features/kubernetes-workload-provisioning/internal/contracts"
)

func (a *ClusterInfoAdapter) openWatch(ctx context.Context, resource, ns string) (watch.Interface, error) {
	cs, err := a.clientset()
	if err != nil {
		return nil, err
	}
	if resource == contracts.WatchResourceEvents {
		w, err := cs.CoreV1().Events(ns).Watch(ctx, metav1.ListOptions{})
		return w, mapClusterError(err)
	}
	w, err := cs.CoreV1().Pods(ns).Watch(ctx, metav1.ListOptions{})
	return w, mapClusterError(err)
}

func (a *ClusterInfoAdapter) watchEvent(in watch.Event) (contracts.WatchEvent, bool) {
	out := contracts.WatchEvent{Type: string(in.Type)}
	switch object := in.Object.(type) {
	case *corev1.Pod:
		pod := toPodInfo(*object)
		out.Pod = &pod
	case *corev1.Event:
		event := a.toEventInfo(*object)
		out.Event = &event
	default:
		return out, false
	}
	return out, true
}

func forwardWatch(ctx context.Context, w watch.Interface, merged chan<- watch.Event, done context.CancelFunc) {
	defer done()
	defer w.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case event, open := <-w.ResultChan():
			if !open {
				return
			}
			select {
			case merged <- event:
			case <-ctx.Done():
				return
			}
		}
	}
}

func (a *ClusterInfoAdapter) Watch(ctx context.Context, resource string, namespaces []string, emit func(contracts.WatchEvent) error) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	merged := make(chan watch.Event)
	var forwards errgroup.Group
	for _, ns := range namespaces {
		w, err := a.openWatch(ctx, resource, ns)
		if err != nil {
			return err
		}
		forwards.Go(func() error {
			forwardWatch(ctx, w, merged, cancel)
			return nil
		})
	}
	for {
		select {
		case <-ctx.Done():
			return nil
		case in := <-merged:
			if out, ok := a.watchEvent(in); ok {
				if err := emit(out); err != nil {
					return err
				}
			}
		}
	}
}
