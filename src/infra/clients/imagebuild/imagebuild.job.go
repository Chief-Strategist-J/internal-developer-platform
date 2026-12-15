/*
ALGORITHM & ARCHITECTURE BLUEPRINT: ISOLATED IMAGE BUILD JOBS (SV-17, SV-33, SV-35, SV-36, SV-80, O-30)

 1. Role:
    - Runs one rootless daemonless BuildKit build per run as a Kubernetes Job in a dedicated builder namespace through the shared Kubernetes clientset; the API host never executes repository code.
 2. Invariants:
    - Job name derives from the run id so Submit looks up an existing Job before creating one (unknown outcome safe); no service account token is mounted, no platform secret is in the Job env, the long-lived source token never enters the Job (the init container only fetches a short-lived URL).
    - Pod runs non-root with a read-only root file system, dropped capabilities, resource limits, activeDeadlineSeconds and ttlSecondsAfterFinished; the digest is read from the termination message and validated as sha256.
    - Orphaned Jobs (label idp.build/run) older than a cutoff are deleted by ReapOrphans. Zero inline comments below this header.
*/
package imagebuild

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"
)

const (
	LabelRun        = "idp.build/run"
	LabelTenant     = "idp.build/tenant"
	jobNamePrefix   = "idp-build-"
	workspaceVolume = "workspace"
	workspacePath   = "/workspace"
	metadataDigest  = "containerimage.digest"
	buildctlBinary  = "buildctl-daemonless.sh"
	terminationPath = "/dev/termination-log"
	nonRootUser     = int64(1000)
)

var ErrJobFailed = errors.New("isolated build job failed")

type JobConfig struct {
	Namespace           string
	BuilderImage        string
	FetchImage          string
	ActiveDeadlineSecs  int64
	TTLSecondsAfterDone int32
	CPURequest          string
	CPULimit            string
	MemoryRequest       string
	MemoryLimit         string
	PollInterval        time.Duration
}

type JobSpec struct {
	RunID      string
	TenantHash string
	Tag        string
	SourceURL  string
	ContextDir string
	Dockerfile string
	Target     string
}

type JobBuilder struct {
	cs  kubernetes.Interface
	cfg JobConfig
}

func NewJobBuilder(cs kubernetes.Interface, cfg JobConfig) *JobBuilder {
	return &JobBuilder{cs: cs, cfg: cfg}
}

func JobName(runID string) string { return jobNamePrefix + runID }

func (b *JobBuilder) BuildctlArgs(spec JobSpec) ([]string, error) {
	if !tagPattern.MatchString(spec.Tag) || (spec.Target != "" && !targetPattern.MatchString(spec.Target)) {
		return nil, ErrBadSpec
	}
	for _, p := range []string{spec.ContextDir, spec.Dockerfile} {
		if p == "" || p[0] == '-' || p[0] == '/' || containsParent(p) {
			return nil, ErrBadSpec
		}
	}
	args := []string{"build", "--frontend", "dockerfile.v0", "--local", "context=" + workspacePath + "/" + spec.ContextDir,
		"--local", "dockerfile=" + workspacePath, "--opt", "filename=" + spec.Dockerfile,
		"--output", "type=image,name=" + spec.Tag + ",push=true", "--metadata-file", terminationPath}
	if spec.Target != "" {
		args = append(args, "--opt", "target="+spec.Target)
	}
	return args, nil
}

func containsParent(p string) bool {
	for _, seg := range splitPath(p) {
		if seg == parentSegment {
			return true
		}
	}
	return false
}

func splitPath(p string) []string {
	var out []string
	start := 0
	for i := 0; i <= len(p); i++ {
		if i == len(p) || p[i] == '/' {
			out = append(out, p[start:i])
			start = i + 1
		}
	}
	return out
}

func (b *JobBuilder) Submit(ctx context.Context, spec JobSpec) error {
	jobs := b.cs.BatchV1().Jobs(b.cfg.Namespace)
	if _, err := jobs.Get(ctx, JobName(spec.RunID), metav1.GetOptions{}); err == nil {
		return nil
	} else if !apierrors.IsNotFound(err) {
		return err
	}
	job, err := b.jobFor(spec)
	if err != nil {
		return err
	}
	if _, err := jobs.Create(ctx, job, metav1.CreateOptions{}); err != nil && !apierrors.IsAlreadyExists(err) {
		return err
	}
	return nil
}

func (b *JobBuilder) jobFor(spec JobSpec) (*batchv1.Job, error) {
	args, err := b.BuildctlArgs(spec)
	if err != nil {
		return nil, err
	}
	automount, backoff, deadline, ttl := false, int32(0), b.cfg.ActiveDeadlineSecs, b.cfg.TTLSecondsAfterDone
	labels := map[string]string{LabelRun: spec.RunID, LabelTenant: spec.TenantHash}
	return &batchv1.Job{
		ObjectMeta: metav1.ObjectMeta{Name: JobName(spec.RunID), Namespace: b.cfg.Namespace, Labels: labels},
		Spec: batchv1.JobSpec{
			BackoffLimit: &backoff, ActiveDeadlineSeconds: &deadline, TTLSecondsAfterFinished: &ttl,
			Template: corev1.PodTemplateSpec{
				ObjectMeta: metav1.ObjectMeta{Labels: labels},
				Spec: corev1.PodSpec{
					RestartPolicy: corev1.RestartPolicyNever, AutomountServiceAccountToken: &automount,
					Volumes:        []corev1.Volume{{Name: workspaceVolume, VolumeSource: corev1.VolumeSource{EmptyDir: &corev1.EmptyDirVolumeSource{}}}},
					InitContainers: []corev1.Container{b.fetchContainer(spec)},
					Containers:     []corev1.Container{b.buildContainer(args)},
				},
			},
		},
	}, nil
}

func (b *JobBuilder) hardened() *corev1.SecurityContext {
	no, yes, user := false, true, nonRootUser
	return &corev1.SecurityContext{
		RunAsNonRoot: &yes, RunAsUser: &user, AllowPrivilegeEscalation: &no, ReadOnlyRootFilesystem: &yes,
		Capabilities: &corev1.Capabilities{Drop: []corev1.Capability{"ALL"}},
	}
}

func (b *JobBuilder) limits() corev1.ResourceRequirements {
	return corev1.ResourceRequirements{
		Requests: corev1.ResourceList{corev1.ResourceCPU: resource.MustParse(b.cfg.CPURequest), corev1.ResourceMemory: resource.MustParse(b.cfg.MemoryRequest)},
		Limits:   corev1.ResourceList{corev1.ResourceCPU: resource.MustParse(b.cfg.CPULimit), corev1.ResourceMemory: resource.MustParse(b.cfg.MemoryLimit)},
	}
}

func (b *JobBuilder) fetchContainer(spec JobSpec) corev1.Container {
	return corev1.Container{
		Name: "fetch-source", Image: b.cfg.FetchImage, SecurityContext: b.hardened(), Resources: b.limits(),
		Command:      []string{"sh", "-c", "wget -q -O - \"$SOURCE_URL\" | tar -xz --strip-components=1 -C " + workspacePath},
		Env:          []corev1.EnvVar{{Name: "SOURCE_URL", Value: spec.SourceURL}},
		VolumeMounts: []corev1.VolumeMount{{Name: workspaceVolume, MountPath: workspacePath}},
	}
}

func (b *JobBuilder) buildContainer(args []string) corev1.Container {
	return corev1.Container{
		Name: "build", Image: b.cfg.BuilderImage, SecurityContext: b.hardened(), Resources: b.limits(),
		Command: []string{buildctlBinary}, Args: args, TerminationMessagePolicy: corev1.TerminationMessageReadFile,
		VolumeMounts: []corev1.VolumeMount{{Name: workspaceVolume, MountPath: workspacePath, ReadOnly: true}},
	}
}

func (b *JobBuilder) Await(ctx context.Context, runID string) (string, error) {
	ticker := time.NewTicker(b.cfg.PollInterval)
	defer ticker.Stop()
	for {
		done, digest, err := b.state(ctx, runID)
		if err != nil || done {
			return digest, err
		}
		select {
		case <-ctx.Done():
			return "", ctx.Err()
		case <-ticker.C:
		}
	}
}

func (b *JobBuilder) state(ctx context.Context, runID string) (bool, string, error) {
	job, err := b.cs.BatchV1().Jobs(b.cfg.Namespace).Get(ctx, JobName(runID), metav1.GetOptions{})
	if err != nil {
		return false, "", err
	}
	if job.Status.Failed > 0 {
		return true, "", ErrJobFailed
	}
	if job.Status.Succeeded == 0 {
		return false, "", nil
	}
	digest, err := b.terminationDigest(ctx, runID)
	return true, digest, err
}

func (b *JobBuilder) terminationDigest(ctx context.Context, runID string) (string, error) {
	pods, err := b.cs.CoreV1().Pods(b.cfg.Namespace).List(ctx, metav1.ListOptions{LabelSelector: LabelRun + "=" + runID})
	if err != nil {
		return "", err
	}
	for _, p := range pods.Items {
		for _, st := range p.Status.ContainerStatuses {
			if st.Name == "build" && st.State.Terminated != nil {
				return ParseMetadataDigest(st.State.Terminated.Message)
			}
		}
	}
	return "", ErrBadDigest
}

func ParseMetadataDigest(message string) (string, error) {
	var meta map[string]json.RawMessage
	if len(message) > 4096 || json.Unmarshal([]byte(message), &meta) != nil {
		return "", ErrBadDigest
	}
	var digest string
	if json.Unmarshal(meta[metadataDigest], &digest) != nil {
		return "", ErrBadDigest
	}
	return ParseDigest(digest)
}

func (b *JobBuilder) Delete(ctx context.Context, runID string) error {
	policy := metav1.DeletePropagationBackground
	err := b.cs.BatchV1().Jobs(b.cfg.Namespace).Delete(ctx, JobName(runID), metav1.DeleteOptions{PropagationPolicy: &policy})
	if apierrors.IsNotFound(err) {
		return nil
	}
	return err
}

func (b *JobBuilder) ReapOrphans(ctx context.Context, olderThan time.Time) (int, error) {
	list, err := b.cs.BatchV1().Jobs(b.cfg.Namespace).List(ctx, metav1.ListOptions{LabelSelector: LabelRun})
	if err != nil {
		return 0, err
	}
	reaped := 0
	for _, j := range list.Items {
		if j.CreationTimestamp.Time.Before(olderThan) {
			if derr := b.Delete(ctx, j.Labels[LabelRun]); derr != nil {
				return reaped, derr
			}
			reaped++
		}
	}
	return reaped, nil
}
