/*
ALGORITHM & ARCHITECTURE BLUEPRINT: ISOLATED BUILD JOB TESTS (SV-17, SV-33, SV-80, O-30)

 1. Role:
    - Verifies Job hardening fields, idempotent submit, digest parsing from the termination message, deadline and orphan reaping with a fake clientset.
 2. Invariants:
    - Written but not run in the authoring session; zero sleeps; zero inline comments below this header.
*/
package imagebuild

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	networkingv1 "k8s.io/api/networking/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes/fake"
)

const jobTestNamespace = "idp-builds"

func jobTestBuilder() (*JobBuilder, *fake.Clientset) {
	cs := fake.NewSimpleClientset()
	return NewJobBuilder(cs, JobConfig{
		Namespace: jobTestNamespace, BuilderImage: "builder:1", FetchImage: "fetch:1", ActiveDeadlineSecs: 600, TTLSecondsAfterDone: 60,
		CPURequest: "100m", CPULimit: "1", MemoryRequest: "128Mi", MemoryLimit: "1Gi", PollInterval: time.Millisecond,
		EphemeralRequest: "1Gi", EphemeralLimit: "4Gi", WorkspaceSizeLimit: "2Gi", MaxArchiveBytes: 1000, MaxExtractBytes: 2000, MaxExtractFiles: 30,
		NetworkPolicyName: "idp-builds-egress-allow-list",
	}), cs
}

func TestJobBoundsFetchAndStorageSV_33(t *testing.T) {
	b, cs := jobTestBuilder()
	if err := b.Submit(context.Background(), jobTestSpec()); err != nil {
		t.Fatal(err)
	}
	job, err := cs.BatchV1().Jobs(jobTestNamespace).Get(context.Background(), JobName("drun_1"), metav1.GetOptions{})
	if err != nil {
		t.Fatal(err)
	}
	pod := job.Spec.Template.Spec
	if pod.SecurityContext == nil || pod.SecurityContext.SeccompProfile == nil || pod.SecurityContext.SeccompProfile.Type != corev1.SeccompProfileTypeRuntimeDefault {
		t.Fatalf("pod seccomp: %+v", pod.SecurityContext)
	}
	if lim := pod.Volumes[0].EmptyDir.SizeLimit; lim == nil || lim.String() != "2Gi" {
		t.Fatalf("emptyDir size limit: %v", lim)
	}
	for _, c := range append(pod.InitContainers, pod.Containers...) {
		if c.SecurityContext.SeccompProfile == nil || c.Resources.Limits.StorageEphemeral().String() != "4Gi" || c.Resources.Requests.StorageEphemeral().String() != "1Gi" {
			t.Fatalf("container %s seccomp or ephemeral storage missing", c.Name)
		}
	}
	fetch := pod.InitContainers[0]
	env := map[string]string{}
	for _, e := range fetch.Env {
		env[e.Name] = e.Value
	}
	if env[envMaxArchive] != "1000" || env[envMaxExtract] != "2000" || env[envMaxFiles] != "30" || strings.Contains(fetch.Command[2], "| tar -xz") {
		t.Fatalf("fetch not bounded: %v %v", env, fetch.Command)
	}
}

func TestJobNameAndCleanupShareOneKeySV_80(t *testing.T) {
	if JobName("DRun_1") != JobName("drun_1") || JobName("drun_1") != jobNamePrefix+"drun-1" {
		t.Fatalf("names differ: %s %s", JobName("DRun_1"), JobName("drun_1"))
	}
	b, cs := jobTestBuilder()
	spec := jobTestSpec()
	spec.RunID = "DRun_1"
	if err := b.Submit(context.Background(), spec); err != nil {
		t.Fatal(err)
	}
	if err := b.Delete(context.Background(), "drun_1"); err != nil {
		t.Fatal(err)
	}
	list, _ := cs.BatchV1().Jobs(jobTestNamespace).List(context.Background(), metav1.ListOptions{})
	if len(list.Items) != 0 {
		t.Fatalf("job survived cleanup: %d", len(list.Items))
	}
}

func TestRequireNetworkPolicyFailsClosedSV_17(t *testing.T) {
	b, cs := jobTestBuilder()
	if err := b.RequireNetworkPolicy(context.Background()); !errors.Is(err, ErrNetworkPolicyMissing) {
		t.Fatalf("err = %v", err)
	}
	np := &networkingv1.NetworkPolicy{ObjectMeta: metav1.ObjectMeta{Name: "idp-builds-egress-allow-list", Namespace: jobTestNamespace}}
	if _, err := cs.NetworkingV1().NetworkPolicies(jobTestNamespace).Create(context.Background(), np, metav1.CreateOptions{}); err != nil {
		t.Fatal(err)
	}
	if err := b.RequireNetworkPolicy(context.Background()); err != nil {
		t.Fatal(err)
	}
}

func jobTestSpec() JobSpec {
	return JobSpec{RunID: "drun_1", TenantHash: "th", Tag: "reg/app:drun_1", SourceURL: "https://src.example/x", ContextDir: ".", Dockerfile: "Dockerfile"}
}

func TestJobIsHardenedSV_33(t *testing.T) {
	b, cs := jobTestBuilder()
	if err := b.Submit(context.Background(), jobTestSpec()); err != nil {
		t.Fatal(err)
	}
	job, err := cs.BatchV1().Jobs(jobTestNamespace).Get(context.Background(), JobName("drun_1"), metav1.GetOptions{})
	if err != nil {
		t.Fatal(err)
	}
	pod := job.Spec.Template.Spec
	if pod.AutomountServiceAccountToken == nil || *pod.AutomountServiceAccountToken || job.Spec.ActiveDeadlineSeconds == nil || job.Spec.TTLSecondsAfterFinished == nil {
		t.Fatalf("pod not hardened: %+v", pod)
	}
	for _, c := range append(pod.InitContainers, pod.Containers...) {
		sc := c.SecurityContext
		if sc == nil || !*sc.RunAsNonRoot || !*sc.ReadOnlyRootFilesystem || *sc.AllowPrivilegeEscalation || len(sc.Capabilities.Drop) != 1 {
			t.Fatalf("container %s not hardened", c.Name)
		}
		for _, e := range c.Env {
			if strings.Contains(strings.ToLower(e.Name), "token") {
				t.Fatalf("token env in %s", c.Name)
			}
		}
	}
}

func TestJobSubmitIsIdempotentO_30(t *testing.T) {
	b, cs := jobTestBuilder()
	for i := 0; i < 2; i++ {
		if err := b.Submit(context.Background(), jobTestSpec()); err != nil {
			t.Fatal(err)
		}
	}
	list, _ := cs.BatchV1().Jobs(jobTestNamespace).List(context.Background(), metav1.ListOptions{})
	if len(list.Items) != 1 {
		t.Fatalf("jobs = %d", len(list.Items))
	}
}

func TestBuildctlArgsRejectInjectionSV_40(t *testing.T) {
	b, _ := jobTestBuilder()
	spec := jobTestSpec()
	spec.Dockerfile = "-x"
	if _, err := b.BuildctlArgs(spec); err == nil {
		t.Fatal("dash path accepted")
	}
	spec = jobTestSpec()
	spec.ContextDir = "a/../../b"
	if _, err := b.BuildctlArgs(spec); err == nil {
		t.Fatal("parent path accepted")
	}
}

func TestParseMetadataDigestSV_12(t *testing.T) {
	good := `{"containerimage.digest":"sha256:` + strings.Repeat("b", 64) + `","other":1}`
	if _, err := ParseMetadataDigest(good); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{``, `{}`, `{"containerimage.digest":"latest"}`, `nope`} {
		if _, err := ParseMetadataDigest(bad); err == nil {
			t.Fatalf("accepted %q", bad)
		}
	}
}

func TestAwaitReportsFailedJobAndHonorsDeadlineSV_80(t *testing.T) {
	b, cs := jobTestBuilder()
	_ = b.Submit(context.Background(), jobTestSpec())
	job, _ := cs.BatchV1().Jobs(jobTestNamespace).Get(context.Background(), JobName("drun_1"), metav1.GetOptions{})
	job.Status = batchv1.JobStatus{Failed: 1}
	_, _ = cs.BatchV1().Jobs(jobTestNamespace).UpdateStatus(context.Background(), job, metav1.UpdateOptions{})
	if _, err := b.Await(context.Background(), "drun_1"); err != ErrJobFailed {
		t.Fatalf("err = %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_ = b.Submit(context.Background(), JobSpec{RunID: "drun_2", Tag: "reg/app:drun_2", ContextDir: ".", Dockerfile: "Dockerfile"})
	if _, err := b.Await(ctx, "drun_2"); err == nil {
		t.Fatal("cancelled await returned no error")
	}
}

func TestReapOrphansDeletesOldJobsO_30(t *testing.T) {
	b, cs := jobTestBuilder()
	_ = b.Submit(context.Background(), jobTestSpec())
	job, _ := cs.BatchV1().Jobs(jobTestNamespace).Get(context.Background(), JobName("drun_1"), metav1.GetOptions{})
	job.CreationTimestamp = metav1.NewTime(time.Now().Add(-time.Hour))
	_, _ = cs.BatchV1().Jobs(jobTestNamespace).Update(context.Background(), job, metav1.UpdateOptions{})
	n, err := b.ReapOrphans(context.Background(), time.Now().Add(-time.Minute))
	if err != nil || n != 1 {
		t.Fatalf("reaped = %d err = %v", n, err)
	}
}
