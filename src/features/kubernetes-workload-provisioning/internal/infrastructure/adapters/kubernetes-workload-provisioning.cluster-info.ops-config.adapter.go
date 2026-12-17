/*
ALGORITHM & ARCHITECTURE BLUEPRINT: CONFIGMAP & SECRET METADATA ADAPTER (V.3 role 11)

 1. Role:
    - Live client-go operations for Section 10 (ConfigMaps CRUD and Secrets metadata-only + controlled create/update).
 2. Invariants:
    - Secret values (Data/StringData) are NEVER returned on any read or write response, log, or error.
    - Every function <= 30 non-blank lines and <= 5 parameters; zero inline comments below this header.
*/
package adapters

import (
	"context"
	"sort"

	"internal-developer-platform/src/features/kubernetes-workload-provisioning/internal/contracts"

	corev1 "k8s.io/api/core/v1"
	k8serrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"
)

func (a *ClusterInfoAdapter) ListConfigMaps(ctx context.Context, namespaces []string) (contracts.ListPage[contracts.ConfigMapInfo], error) {
	return collectBy(ctx, a, namespaces, a.listNamespaceConfigMaps, func(x, y contracts.ConfigMapInfo) bool {
		return x.Namespace+x.Name < y.Namespace+y.Name
	})
}

func (a *ClusterInfoAdapter) listNamespaceConfigMaps(ctx context.Context, ns string) ([]contracts.ConfigMapInfo, bool, error) {
	cs, err := a.clientset()
	if err != nil {
		return nil, false, err
	}
	var list *corev1.ConfigMapList
	err = a.call(ctx, true, func(c context.Context) (e error) {
		list, e = cs.CoreV1().ConfigMaps(ns).List(c, metav1.ListOptions{Limit: int64(a.params.MaxItems)})
		return e
	})
	if err != nil {
		return nil, false, err
	}
	out := make([]contracts.ConfigMapInfo, 0, len(list.Items))
	for _, cm := range list.Items {
		out = append(out, a.toConfigMapInfo(cm))
	}
	return out, list.Continue != "", nil
}

func (a *ClusterInfoAdapter) toConfigMapInfo(cm corev1.ConfigMap) contracts.ConfigMapInfo {
	binKeys := make([]string, 0, len(cm.BinaryData))
	for k := range cm.BinaryData {
		binKeys = append(binKeys, k)
	}
	sort.Strings(binKeys)
	return contracts.ConfigMapInfo{
		Namespace: cm.Namespace, Name: cm.Name, Keys: sortedStringKeys(cm.Data),
		BinaryKeys: binKeys, Labels: a.sanitizeLabels(cm.Labels),
		ResourceVersion: cm.ResourceVersion, CreatedAt: cm.CreationTimestamp.Time,
	}
}

func (a *ClusterInfoAdapter) GetConfigMap(ctx context.Context, namespace, name string) (contracts.ConfigMapDetail, error) {
	cs, err := a.clientset()
	if err != nil {
		return contracts.ConfigMapDetail{}, err
	}
	var cm *corev1.ConfigMap
	err = a.call(ctx, true, func(c context.Context) (e error) {
		cm, e = cs.CoreV1().ConfigMaps(namespace).Get(c, name, metav1.GetOptions{})
		return e
	})
	if err != nil {
		return contracts.ConfigMapDetail{}, err
	}
	return a.toConfigMapDetail(*cm), nil
}

func (a *ClusterInfoAdapter) toConfigMapDetail(cm corev1.ConfigMap) contracts.ConfigMapDetail {
	data := make(map[string]string, len(cm.Data))
	for k, v := range cm.Data {
		data[k] = redactAndBound(v, 0)
	}
	return contracts.ConfigMapDetail{ConfigMapInfo: a.toConfigMapInfo(cm), Data: data}
}

func (a *ClusterInfoAdapter) CreateConfigMap(ctx context.Context, req contracts.CreateConfigMapRequest, dryRun bool) (contracts.ConfigMapDetail, error) {
	cs, err := a.clientset()
	if err != nil {
		return contracts.ConfigMapDetail{}, err
	}
	cm := &corev1.ConfigMap{
		ObjectMeta: metav1.ObjectMeta{Name: req.Name, Namespace: req.Namespace, Labels: mergedWorkloadLabels(req.Name, req.Labels)},
		Data:       req.Data,
	}
	var created *corev1.ConfigMap
	err = a.call(ctx, false, func(c context.Context) (e error) {
		created, e = cs.CoreV1().ConfigMaps(req.Namespace).Create(c, cm, createOptions(dryRun))
		return e
	})
	if err != nil {
		return contracts.ConfigMapDetail{}, err
	}
	return a.toConfigMapDetail(*created), nil
}

func (a *ClusterInfoAdapter) UpdateConfigMap(ctx context.Context, namespace, name string, req contracts.UpdateConfigMapRequest) (contracts.ConfigMapDetail, error) {
	cs, err := a.clientset()
	if err != nil {
		return contracts.ConfigMapDetail{}, err
	}
	var updated *corev1.ConfigMap
	err = a.call(ctx, false, func(c context.Context) error {
		cm, e := cs.CoreV1().ConfigMaps(namespace).Get(c, name, metav1.GetOptions{})
		if e != nil {
			return e
		}
		if req.Data != nil {
			cm.Data = req.Data
		}
		if len(req.Labels) > 0 {
			if cm.Labels == nil {
				cm.Labels = map[string]string{}
			}
			for k, v := range req.Labels {
				cm.Labels[k] = v
			}
		}
		updated, e = cs.CoreV1().ConfigMaps(namespace).Update(c, cm, metav1.UpdateOptions{})
		return e
	})
	if err != nil {
		return contracts.ConfigMapDetail{}, err
	}
	return a.toConfigMapDetail(*updated), nil
}

func (a *ClusterInfoAdapter) DeleteConfigMap(ctx context.Context, namespace, name string) error {
	cs, err := a.clientset()
	if err != nil {
		return err
	}
	return a.call(ctx, false, func(c context.Context) error {
		return cs.CoreV1().ConfigMaps(namespace).Delete(c, name, metav1.DeleteOptions{})
	})
}

func (a *ClusterInfoAdapter) ListSecrets(ctx context.Context, namespaces []string) (contracts.ListPage[contracts.SecretMetadataInfo], error) {
	return collectBy(ctx, a, namespaces, a.listNamespaceSecrets, func(x, y contracts.SecretMetadataInfo) bool {
		return x.Namespace+x.Name < y.Namespace+y.Name
	})
}

func (a *ClusterInfoAdapter) listNamespaceSecrets(ctx context.Context, ns string) ([]contracts.SecretMetadataInfo, bool, error) {
	cs, err := a.clientset()
	if err != nil {
		return nil, false, err
	}
	var list *corev1.SecretList
	err = a.call(ctx, true, func(c context.Context) (e error) {
		list, e = cs.CoreV1().Secrets(ns).List(c, metav1.ListOptions{Limit: int64(a.params.MaxItems)})
		return e
	})
	if err != nil {
		return nil, false, err
	}
	out := make([]contracts.SecretMetadataInfo, 0, len(list.Items))
	for _, s := range list.Items {
		out = append(out, a.toSecretMetadata(s))
	}
	return out, list.Continue != "", nil
}

func (a *ClusterInfoAdapter) GetSecret(ctx context.Context, namespace, name string) (contracts.SecretMetadataInfo, error) {
	cs, err := a.clientset()
	if err != nil {
		return contracts.SecretMetadataInfo{}, err
	}
	var sec *corev1.Secret
	err = a.call(ctx, true, func(c context.Context) (e error) {
		sec, e = cs.CoreV1().Secrets(namespace).Get(c, name, metav1.GetOptions{})
		return e
	})
	if err != nil {
		return contracts.SecretMetadataInfo{}, err
	}
	return a.toSecretMetadata(*sec), nil
}

func (a *ClusterInfoAdapter) CreateOrUpdateSecret(ctx context.Context, req contracts.CreateSecretRequest, dryRun bool) (contracts.SecretMetadataInfo, bool, error) {
	cs, err := a.clientset()
	if err != nil {
		return contracts.SecretMetadataInfo{}, false, err
	}
	sec := buildCoreSecret(req)
	var saved *corev1.Secret
	created := false
	err = a.call(ctx, false, func(c context.Context) (e error) {
		if !req.Upsert {
			saved, e = cs.CoreV1().Secrets(req.Namespace).Create(c, sec, createOptions(dryRun))
			created = e == nil
			return e
		}
		saved, created, e = upsertCoreSecret(c, cs, sec, dryRun)
		return e
	})
	if err != nil {
		return contracts.SecretMetadataInfo{}, false, err
	}
	return a.toSecretMetadata(*saved), created, nil
}

func upsertCoreSecret(ctx context.Context, cs kubernetes.Interface, sec *corev1.Secret, dryRun bool) (*corev1.Secret, bool, error) {
	existing, err := cs.CoreV1().Secrets(sec.Namespace).Get(ctx, sec.Name, metav1.GetOptions{})
	if k8serrors.IsNotFound(err) {
		out, createErr := cs.CoreV1().Secrets(sec.Namespace).Create(ctx, sec, createOptions(dryRun))
		return out, createErr == nil, createErr
	}
	if err != nil {
		return nil, false, err
	}
	existing.Type = sec.Type
	existing.Data = sec.Data
	existing.StringData = sec.StringData
	existing.Labels = sec.Labels
	opts := metav1.UpdateOptions{}
	if dryRun {
		opts.DryRun = []string{metav1.DryRunAll}
	}
	out, updErr := cs.CoreV1().Secrets(sec.Namespace).Update(ctx, existing, opts)
	return out, false, updErr
}

func buildCoreSecret(req contracts.CreateSecretRequest) *corev1.Secret {
	data := make(map[string][]byte, len(req.Data))
	for k, v := range req.Data {
		data[k] = []byte(v)
	}
	return &corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{Name: req.Name, Namespace: req.Namespace, Labels: mergedWorkloadLabels(req.Name, req.Labels)},
		Type:       corev1.SecretType(req.Type),
		Data:       data,
		StringData: req.StringData,
	}
}

func (a *ClusterInfoAdapter) toSecretMetadata(s corev1.Secret) contracts.SecretMetadataInfo {
	keySet := map[string]bool{}
	for k := range s.Data {
		keySet[k] = true
	}
	for k := range s.StringData {
		keySet[k] = true
	}
	keys := make([]string, 0, len(keySet))
	for k := range keySet {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return contracts.SecretMetadataInfo{
		Namespace: s.Namespace, Name: s.Name, Type: string(s.Type),
		Keys: keys, Labels: a.sanitizeLabels(s.Labels),
		ResourceVersion: s.ResourceVersion, CreatedAt: s.CreationTimestamp.Time,
	}
}
