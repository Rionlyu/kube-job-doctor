package e2e

import (
	"bytes"
	"context"
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	v1alpha1 "github.com/Rionlyu/queueflight/api/v1alpha1"
)

const (
	e2eOptIn = "QUEUEFLIGHT_E2E"

	kindVersion      = "v0.32.0"
	kubernetesVer    = "v1.36.1"
	kindNodeImage    = "kindest/node:v1.36.1@sha256:3489c7674813ba5d8b1a9977baea8a6e553784dab7b84759d1014dbd78f7ebd5"
	kueueVersion     = "v0.18.3"
	kueueManifestURL = "https://github.com/kubernetes-sigs/kueue/releases/download/v0.18.3/manifests.yaml"
	kueueManifestSHA = "d605eec48cc2c557ba5f3f66111af1f1265368dab1497eacc2292a140b023737"
	kueueImage       = "registry.k8s.io/kueue/kueue:v0.18.3"
	kueueImagePinned = "registry.k8s.io/kueue/kueue:v0.18.3@sha256:f0a6e65d300269ef525a07fdde8ce73df551856d881d1f0aadcf440dc6ea0b5a"
	agnhostImage     = "registry.k8s.io/e2e-test-images/agnhost:2.53@sha256:99c6b4bb4a1e1df3f0b3752168c89358794d02258ebebc26bf21c29399011a85"

	manifestOverride = "QUEUEFLIGHT_KUEUE_MANIFEST"
	manifestLimit    = 8 << 20
)

//go:embed testdata/*.yaml
var scenarioManifests embed.FS

type kindHarness struct {
	repoRoot    string
	clusterName string
	namespace   string
	kubeconfig  string
	binary      string
	env         []string
}

func TestKindScenarios(t *testing.T) {
	if os.Getenv(e2eOptIn) != "1" {
		t.Skipf("E2E not executed: set %s=1 to create the pinned disposable Kind cluster", e2eOptIn)
	}
	preflight(t)

	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Minute)
	defer cancel()

	repoRoot := repositoryRoot(t)
	tempDir := t.TempDir()
	manifestPath := acquireKueueManifest(t, ctx, tempDir)
	binary := filepath.Join(tempDir, "queueflight")
	if output, err := runCommand(ctx, sanitizeEnvironment(os.Environ(), ""), repoRoot, nil,
		"go", "build", "-trimpath", "-o", binary, "./cmd/queueflight"); err != nil {
		t.Fatalf("build QueueFlight for E2E: %v\n%s", err, output)
	}

	suffix := fmt.Sprintf("%x-%x", os.Getpid(), time.Now().UnixNano())
	h := &kindHarness{
		repoRoot:    repoRoot,
		clusterName: "qf-e2e-" + suffix,
		namespace:   "queueflight-e2e-" + suffix,
		kubeconfig:  filepath.Join(tempDir, "kind.kubeconfig"),
		binary:      binary,
	}
	h.env = sanitizeEnvironment(os.Environ(), h.kubeconfig)
	t.Cleanup(func() {
		cleanupCtx, cleanupCancel := context.WithTimeout(context.Background(), 3*time.Minute)
		defer cleanupCancel()
		output, err := runCommand(cleanupCtx, h.env, repoRoot, nil,
			"kind", "delete", "cluster", "--name", h.clusterName)
		if err != nil {
			t.Errorf("delete disposable Kind cluster: %v\n%s", err, output)
		}
	})

	if output, err := runCommand(ctx, h.env, repoRoot, nil,
		"kind", "create", "cluster",
		"--name", h.clusterName,
		"--image", kindNodeImage,
		"--kubeconfig", h.kubeconfig,
		"--wait", "5m"); err != nil {
		t.Fatalf("create pinned Kind cluster: %v\n%s", err, output)
	}
	t.Cleanup(func() {
		if t.Failed() {
			collectFailureDiagnostics(t, h)
		}
	})

	h.kubectlMust(t, ctx, nil, "apply", "--server-side", "--filename", manifestPath)
	h.kubectlMust(t, ctx, nil,
		"wait", "--namespace", "kueue-system", "--for=condition=Available",
		"deployment/kueue-controller-manager", "--timeout=5m")
	for _, crd := range []string{
		"workloads.kueue.x-k8s.io",
		"localqueues.kueue.x-k8s.io",
		"clusterqueues.kueue.x-k8s.io",
		"resourceflavors.kueue.x-k8s.io",
	} {
		h.kubectlMust(t, ctx, nil, "wait", "--for=condition=Established", "crd/"+crd, "--timeout=2m")
	}

	h.applyEmbedded(t, ctx, "testdata/queues.yaml")
	for _, name := range []string{"queueflight-healthy", "queueflight-quota", "queueflight-unschedulable"} {
		h.kubectlMust(t, ctx, nil,
			"wait", "--for=condition=Active", "clusterqueue/"+name, "--timeout=2m")
	}
	for _, name := range []string{"healthy", "quota", "unschedulable"} {
		h.kubectlMust(t, ctx, nil,
			"wait", "--namespace", h.namespace, "--for=condition=Active",
			"localqueue/"+name, "--timeout=2m")
	}

	t.Run("healthy running Job", func(t *testing.T) {
		h.applyEmbedded(t, ctx, "testdata/healthy-job.yaml")
		workload := h.waitForWorkload(t, ctx, "healthy", 2*time.Minute)
		h.kubectlMust(t, ctx, nil,
			"wait", "--namespace", h.namespace, "--for=condition=Admitted",
			"workload/"+workload, "--timeout=3m")
		if err := h.waitForPodPhase(ctx, "healthy", "Running", 3*time.Minute); err != nil {
			t.Fatal(err)
		}

		diagnosis := h.waitForDiagnosis(t, ctx, "healthy", 2*time.Minute, func(d v1alpha1.Diagnosis) bool {
			primary, ok := primaryFinding(d)
			return ok && d.Outcome == v1alpha1.OutcomeRunning && primary.Reason == v1alpha1.ReasonRunning
		})
		assertPrimary(t, diagnosis, v1alpha1.ReasonRunning, v1alpha1.StageRunning, v1alpha1.OutcomeRunning)
	})

	t.Run("missing LocalQueue", func(t *testing.T) {
		h.applyEmbedded(t, ctx, "testdata/missing-localqueue-job.yaml")
		h.waitForWorkload(t, ctx, "missing-localqueue", 2*time.Minute)

		diagnosis := h.waitForDiagnosis(t, ctx, "missing-localqueue", 2*time.Minute, func(d v1alpha1.Diagnosis) bool {
			primary, ok := primaryFinding(d)
			return ok && primary.Reason == v1alpha1.ReasonLocalQueueNotFound
		})
		assertPrimary(t, diagnosis, v1alpha1.ReasonLocalQueueNotFound, v1alpha1.StageQueueResolution, v1alpha1.OutcomeBlocked)
	})

	t.Run("unavailable quota", func(t *testing.T) {
		h.applyEmbedded(t, ctx, "testdata/quota-holder-job.yaml")
		holder := h.waitForWorkload(t, ctx, "quota-holder", 2*time.Minute)
		h.kubectlMust(t, ctx, nil,
			"wait", "--namespace", h.namespace, "--for=condition=Admitted",
			"workload/"+holder, "--timeout=3m")

		h.applyEmbedded(t, ctx, "testdata/quota-waiter-job.yaml")
		h.waitForWorkload(t, ctx, "quota-waiter", 2*time.Minute)
		diagnosis := h.waitForDiagnosis(t, ctx, "quota-waiter", 3*time.Minute, func(d v1alpha1.Diagnosis) bool {
			primary, ok := primaryFinding(d)
			return ok && primary.Reason == v1alpha1.ReasonWaitingForQuota
		})
		assertPrimary(t, diagnosis, v1alpha1.ReasonWaitingForQuota, v1alpha1.StageQuotaReservation, v1alpha1.OutcomeWaiting)
	})

	t.Run("admitted Job with unschedulable Pod", func(t *testing.T) {
		h.applyEmbedded(t, ctx, "testdata/unschedulable-job.yaml")
		workload := h.waitForWorkload(t, ctx, "unschedulable", 2*time.Minute)
		h.kubectlMust(t, ctx, nil,
			"wait", "--namespace", h.namespace, "--for=condition=Admitted",
			"workload/"+workload, "--timeout=3m")
		if err := h.waitForPodScheduledFalse(ctx, "unschedulable", 3*time.Minute); err != nil {
			t.Fatal(err)
		}

		diagnosis := h.waitForDiagnosis(t, ctx, "unschedulable", 3*time.Minute, func(d v1alpha1.Diagnosis) bool {
			primary, ok := primaryFinding(d)
			return ok && primary.Reason == v1alpha1.ReasonInsufficientResources
		})
		assertPrimary(t, diagnosis, v1alpha1.ReasonInsufficientResources, v1alpha1.StagePodScheduling, v1alpha1.OutcomeBlocked)
		primary, _ := primaryFinding(diagnosis)
		if primary.Confidence != v1alpha1.ConfidenceMessageDerived {
			t.Fatalf("unschedulable confidence = %q, want %q", primary.Confidence, v1alpha1.ConfidenceMessageDerived)
		}
		if !hasFailedSchedulingEvidence(diagnosis, "queueflight.dev/impossible") {
			t.Fatalf("diagnosis did not preserve the real FailedScheduling event: %#v", diagnosis.Evidence)
		}
	})
}

func TestPinnedArtifactMetadata(t *testing.T) {
	if kindVersion != "v0.32.0" || kubernetesVer != "v1.36.1" || kueueVersion != "v0.18.3" {
		t.Fatal("E2E version constants drifted")
	}
	if !strings.Contains(kindNodeImage, kubernetesVer+"@sha256:") {
		t.Fatalf("Kind image %q is not pinned by Kubernetes version and digest", kindNodeImage)
	}
	if len(kueueManifestSHA) != sha256.Size*2 {
		t.Fatalf("Kueue manifest SHA length = %d, want %d", len(kueueManifestSHA), sha256.Size*2)
	}
	if !strings.Contains(kueueImagePinned, kueueImage+"@sha256:") {
		t.Fatalf("Kueue image %q does not pin %q by digest", kueueImagePinned, kueueImage)
	}
	entries, err := scenarioManifests.ReadDir("testdata")
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if !strings.HasSuffix(entry.Name(), "job.yaml") {
			continue
		}
		data, err := scenarioManifests.ReadFile("testdata/" + entry.Name())
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Contains(data, []byte("image: "+agnhostImage)) {
			t.Errorf("%s does not use the pinned agnhost image", entry.Name())
		}
	}
}

func TestPinKueueControllerImage(t *testing.T) {
	input := []byte("containers:\n- image: " + kueueImage + "\n")
	got, err := pinKueueControllerImage(input)
	if err != nil {
		t.Fatalf("pinKueueControllerImage() error = %v", err)
	}
	if !bytes.Contains(got, []byte("image: "+kueueImagePinned)) || bytes.Contains(got, []byte("image: "+kueueImage+"\n")) {
		t.Fatalf("pinKueueControllerImage() = %q", got)
	}
	if _, err := pinKueueControllerImage([]byte("no controller image")); err == nil {
		t.Fatal("pinKueueControllerImage() accepted a manifest without the expected image")
	}
}

func TestSanitizeEnvironment(t *testing.T) {
	input := []string{
		"PATH=/bin",
		"KUBECONFIG=/production/config",
		"AWS_SECRET_ACCESS_KEY=secret",
		"GOOGLE_APPLICATION_CREDENTIALS=/production/key.json",
		"ARM_CLIENT_SECRET=secret",
		"GITHUB_TOKEN=secret",
		"GITHUB_ACTOR=production-user",
		"SSH_AUTH_SOCK=/production/agent.sock",
		"SSH_AGENT_PID=123",
		"DOCKER_CONFIG=/production/docker",
		"DOCKER_CERT_PATH=/production/certs",
		"DOCKER_CONTEXT=production",
		"DOCKER_HOST=unix:///tmp/docker.sock",
	}
	got := sanitizeEnvironment(input, "/tmp/kind.config")
	wantPresent := []string{"PATH=/bin", "DOCKER_HOST=unix:///tmp/docker.sock", "KUBECONFIG=/tmp/kind.config"}
	for _, want := range wantPresent {
		if !containsString(got, want) {
			t.Errorf("sanitized environment missing %q: %#v", want, got)
		}
	}
	for _, item := range got {
		if strings.Contains(item, "production") || strings.Contains(item, "SECRET") {
			t.Errorf("sanitized environment retained credential material: %q", item)
		}
	}
}

func preflight(t *testing.T) {
	t.Helper()
	for _, tool := range []string{"docker", "kind", "kubectl", "go"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skipf("E2E not executed: required tool %q is unavailable", tool)
		}
	}
	if output, err := runCommand(t.Context(), sanitizeEnvironment(os.Environ(), ""), "", nil, "docker", "info"); err != nil {
		t.Skipf("E2E not executed: Docker daemon is unavailable: %v: %s", err, compact(output))
	}

	kindOutput, err := runCommand(t.Context(), sanitizeEnvironment(os.Environ(), ""), "", nil, "kind", "version")
	if err != nil {
		t.Fatalf("inspect Kind version: %v: %s", err, compact(kindOutput))
	}
	if !strings.Contains(kindOutput, "kind "+kindVersion) {
		t.Fatalf("Kind version mismatch: need %s for the pinned node image, got %q", kindVersion, compact(kindOutput))
	}

	kubectlOutput, err := runCommand(t.Context(), sanitizeEnvironment(os.Environ(), ""), "", nil,
		"kubectl", "version", "--client", "--output=json")
	if err != nil {
		t.Fatalf("inspect kubectl version: %v: %s", err, compact(kubectlOutput))
	}
	var version struct {
		ClientVersion struct {
			GitVersion string `json:"gitVersion"`
		} `json:"clientVersion"`
	}
	if err := json.Unmarshal([]byte(kubectlOutput), &version); err != nil {
		t.Fatalf("decode kubectl version: %v: %s", err, compact(kubectlOutput))
	}
	if version.ClientVersion.GitVersion != kubernetesVer {
		t.Fatalf("kubectl version mismatch: need %s, got %q", kubernetesVer, version.ClientVersion.GitVersion)
	}
}

func repositoryRoot(t *testing.T) string {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("resolve E2E source path")
	}
	return filepath.Clean(filepath.Join(filepath.Dir(file), "..", ".."))
}

func acquireKueueManifest(t *testing.T, ctx context.Context, tempDir string) string {
	t.Helper()
	var (
		data []byte
		err  error
	)
	if local := os.Getenv(manifestOverride); local != "" {
		data, err = readLimitedFile(local, manifestLimit)
		if err != nil {
			t.Fatalf("read %s: %v", manifestOverride, err)
		}
	} else {
		data, err = downloadPinnedManifest(ctx)
		if err != nil {
			t.Fatalf("download official Kueue %s manifest: %v", kueueVersion, err)
		}
	}
	if err := verifySHA256(data, kueueManifestSHA); err != nil {
		t.Fatalf("verify Kueue %s manifest: %v", kueueVersion, err)
	}
	data, err = pinKueueControllerImage(data)
	if err != nil {
		t.Fatalf("pin Kueue %s controller image: %v", kueueVersion, err)
	}
	path := filepath.Join(tempDir, "kueue-manifests.yaml")
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatalf("write verified Kueue manifest: %v", err)
	}
	return path
}

func pinKueueControllerImage(data []byte) ([]byte, error) {
	needle := []byte("image: " + kueueImage)
	if count := bytes.Count(data, needle); count != 1 {
		return nil, fmt.Errorf("verified manifest contains %d occurrences of controller image %q, want 1", count, kueueImage)
	}
	return bytes.Replace(data, needle, []byte("image: "+kueueImagePinned), 1), nil
}

func downloadPinnedManifest(ctx context.Context) ([]byte, error) {
	allowedHosts := map[string]bool{
		"github.com":                           true,
		"objects.githubusercontent.com":        true,
		"release-assets.githubusercontent.com": true,
	}
	client := &http.Client{
		Timeout: 2 * time.Minute,
		CheckRedirect: func(req *http.Request, _ []*http.Request) error {
			if !allowedHosts[req.URL.Hostname()] {
				return fmt.Errorf("refuse manifest redirect to %q", req.URL.Hostname())
			}
			return nil
		},
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, kueueManifestURL, nil)
	if err != nil {
		return nil, fmt.Errorf("create manifest request: %w", err)
	}
	response, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("request manifest: %w", err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("manifest request returned %s", response.Status)
	}
	data, err := io.ReadAll(io.LimitReader(response.Body, manifestLimit+1))
	if err != nil {
		return nil, fmt.Errorf("read manifest: %w", err)
	}
	if len(data) > manifestLimit {
		return nil, fmt.Errorf("manifest exceeds %d-byte safety limit", manifestLimit)
	}
	return data, nil
}

func readLimitedFile(path string, limit int64) ([]byte, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > limit {
		return nil, fmt.Errorf("file exceeds %d-byte safety limit", limit)
	}
	return data, nil
}

func verifySHA256(data []byte, expected string) error {
	if _, err := hex.DecodeString(expected); err != nil {
		return fmt.Errorf("invalid pinned SHA-256 %q: %w", expected, err)
	}
	actual := fmt.Sprintf("%x", sha256.Sum256(data))
	if actual != expected {
		return fmt.Errorf("SHA-256 mismatch: got %s, want %s", actual, expected)
	}
	return nil
}

func (h *kindHarness) applyEmbedded(t *testing.T, ctx context.Context, name string) {
	t.Helper()
	data, err := scenarioManifests.ReadFile(name)
	if err != nil {
		t.Fatalf("read embedded E2E manifest %s: %v", name, err)
	}
	rendered := strings.ReplaceAll(string(data), "__NAMESPACE__", h.namespace)
	if strings.Contains(rendered, "__NAMESPACE__") {
		t.Fatalf("render E2E manifest %s: unresolved namespace marker", name)
	}
	h.kubectlMust(t, ctx, strings.NewReader(rendered), "apply", "--filename", "-")
}

func (h *kindHarness) kubectlMust(t *testing.T, ctx context.Context, stdin io.Reader, args ...string) string {
	t.Helper()
	output, err := h.kubectl(ctx, stdin, args...)
	if err != nil {
		t.Fatalf("kubectl %s: %v\n%s", strings.Join(args, " "), err, output)
	}
	return output
}

func (h *kindHarness) kubectl(ctx context.Context, stdin io.Reader, args ...string) (string, error) {
	allArgs := append([]string{"--kubeconfig", h.kubeconfig}, args...)
	return runCommand(ctx, h.env, h.repoRoot, stdin, "kubectl", allArgs...)
}

func (h *kindHarness) waitForWorkload(t *testing.T, parent context.Context, job string, timeout time.Duration) string {
	t.Helper()
	uid := strings.TrimSpace(h.kubectlMust(t, parent, nil,
		"get", "--namespace", h.namespace, "job/"+job,
		"--output=jsonpath={.metadata.uid}"))
	if uid == "" {
		t.Fatalf("Job %s/%s has an empty UID", h.namespace, job)
	}
	ctx, cancel := context.WithTimeout(parent, timeout)
	defer cancel()
	var workload string
	err := poll(ctx, "one UID-linked Workload for Job "+job, func() (bool, string) {
		output, err := h.kubectl(ctx, nil,
			"get", "--namespace", h.namespace, "workloads",
			"--selector", "kueue.x-k8s.io/job-uid="+uid,
			"--output=jsonpath={range .items[*]}{.metadata.name}{\"\\n\"}{end}")
		if err != nil {
			return false, err.Error() + ": " + compact(output)
		}
		names := strings.Fields(output)
		if len(names) != 1 {
			return false, fmt.Sprintf("observed %d Workloads: %q", len(names), output)
		}
		workload = names[0]
		return true, ""
	})
	if err != nil {
		t.Fatal(err)
	}
	return workload
}

func (h *kindHarness) waitForPodPhase(parent context.Context, job, phase string, timeout time.Duration) error {
	ctx, cancel := context.WithTimeout(parent, timeout)
	defer cancel()
	return poll(ctx, fmt.Sprintf("a Pod for Job %s in phase %s", job, phase), func() (bool, string) {
		output, err := h.kubectl(ctx, nil,
			"get", "--namespace", h.namespace, "pods", "--selector", "job-name="+job,
			"--output=jsonpath={range .items[*]}{.status.phase}{\"\\n\"}{end}")
		if err != nil {
			return false, err.Error() + ": " + compact(output)
		}
		for _, observed := range strings.Fields(output) {
			if observed == phase {
				return true, ""
			}
		}
		return false, "observed phases: " + compact(output)
	})
}

func (h *kindHarness) waitForPodScheduledFalse(parent context.Context, job string, timeout time.Duration) error {
	ctx, cancel := context.WithTimeout(parent, timeout)
	defer cancel()
	return poll(ctx, "PodScheduled=False for Job "+job, func() (bool, string) {
		output, err := h.kubectl(ctx, nil,
			"get", "--namespace", h.namespace, "pods", "--selector", "job-name="+job,
			"--output=jsonpath={range .items[*].status.conditions[?(@.type==\"PodScheduled\")]}{.status}{\"\\t\"}{.reason}{\"\\n\"}{end}")
		if err != nil {
			return false, err.Error() + ": " + compact(output)
		}
		if strings.Contains(output, "False\tUnschedulable") {
			return true, ""
		}
		return false, "observed scheduling conditions: " + compact(output)
	})
}

func (h *kindHarness) waitForDiagnosis(
	t *testing.T,
	parent context.Context,
	job string,
	timeout time.Duration,
	ready func(v1alpha1.Diagnosis) bool,
) v1alpha1.Diagnosis {
	t.Helper()
	ctx, cancel := context.WithTimeout(parent, timeout)
	defer cancel()
	var latest v1alpha1.Diagnosis
	err := poll(ctx, "QueueFlight diagnosis for Job "+job, func() (bool, string) {
		diagnosis, output, err := h.diagnose(ctx, job)
		if err != nil {
			return false, err.Error() + ": " + compact(output)
		}
		latest = diagnosis
		if ready(diagnosis) {
			return true, ""
		}
		primary, _ := primaryFinding(diagnosis)
		return false, fmt.Sprintf("outcome=%s stage=%s primary=%s", diagnosis.Outcome, diagnosis.CurrentStage, primary.Reason)
	})
	if err != nil {
		t.Fatal(err)
	}
	return latest
}

func (h *kindHarness) diagnose(ctx context.Context, job string) (v1alpha1.Diagnosis, string, error) {
	output, err := runCommand(ctx, h.env, h.repoRoot, nil, h.binary,
		"explain", "job/"+job,
		"--namespace", h.namespace,
		"--kubeconfig", h.kubeconfig,
		"--request-timeout", "30s",
		"--output", "json")
	if err != nil {
		return v1alpha1.Diagnosis{}, output, err
	}
	var diagnosis v1alpha1.Diagnosis
	if err := json.Unmarshal([]byte(output), &diagnosis); err != nil {
		return v1alpha1.Diagnosis{}, output, fmt.Errorf("decode QueueFlight JSON: %w", err)
	}
	return diagnosis, output, nil
}

func poll(ctx context.Context, description string, check func() (bool, string)) error {
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	last := "no observation"
	for {
		ready, detail := check()
		if ready {
			return nil
		}
		if detail != "" {
			last = detail
		}
		select {
		case <-ctx.Done():
			return fmt.Errorf("wait for %s: %w (last observation: %s)", description, ctx.Err(), last)
		case <-ticker.C:
		}
	}
}

func assertPrimary(
	t *testing.T,
	diagnosis v1alpha1.Diagnosis,
	wantReason v1alpha1.ReasonCode,
	wantStage v1alpha1.LifecycleStage,
	wantOutcome v1alpha1.Outcome,
) {
	t.Helper()
	primary, ok := primaryFinding(diagnosis)
	if !ok {
		t.Fatalf("primary finding %q is absent: %#v", diagnosis.PrimaryFindingID, diagnosis.Findings)
	}
	if primary.Reason != wantReason || primary.Stage != wantStage || diagnosis.Outcome != wantOutcome {
		t.Fatalf("primary diagnosis = reason %q, stage %q, outcome %q; want %q, %q, %q",
			primary.Reason, primary.Stage, diagnosis.Outcome, wantReason, wantStage, wantOutcome)
	}
}

func primaryFinding(diagnosis v1alpha1.Diagnosis) (v1alpha1.Finding, bool) {
	for _, finding := range diagnosis.Findings {
		if finding.ID == diagnosis.PrimaryFindingID {
			return finding, true
		}
	}
	return v1alpha1.Finding{}, false
}

func hasFailedSchedulingEvidence(diagnosis v1alpha1.Diagnosis, fragment string) bool {
	for _, item := range diagnosis.Evidence {
		if item.Category == v1alpha1.EvidenceCategoryEvent &&
			item.RawReason == "FailedScheduling" &&
			item.VersionSensitive &&
			strings.Contains(item.RawMessage, fragment) {
			return true
		}
	}
	return false
}

func collectFailureDiagnostics(t *testing.T, h *kindHarness) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	commands := [][]string{
		{"get", "pods", "--all-namespaces", "--output=wide"},
		{"get", "jobs,workloads,localqueues", "--all-namespaces", "--output=wide"},
		{"get", "clusterqueues,resourceflavors", "--output=wide"},
		{"get", "events", "--all-namespaces", "--sort-by=.metadata.creationTimestamp"},
	}
	for _, args := range commands {
		output, err := h.kubectl(ctx, nil, args...)
		if err != nil {
			t.Logf("failure diagnostic kubectl %s failed: %v\n%s", strings.Join(args, " "), err, output)
			continue
		}
		t.Logf("failure diagnostic kubectl %s:\n%s", strings.Join(args, " "), output)
	}
}

func runCommand(
	ctx context.Context,
	env []string,
	dir string,
	stdin io.Reader,
	name string,
	args ...string,
) (string, error) {
	command := exec.CommandContext(ctx, name, args...)
	command.Env = env
	command.Dir = dir
	command.Stdin = stdin
	var combined bytes.Buffer
	command.Stdout = &combined
	command.Stderr = &combined
	err := command.Run()
	if err != nil {
		if errors.Is(ctx.Err(), context.DeadlineExceeded) || errors.Is(ctx.Err(), context.Canceled) {
			return combined.String(), fmt.Errorf("%s: %w", name, ctx.Err())
		}
		return combined.String(), fmt.Errorf("%s: %w", name, err)
	}
	return combined.String(), nil
}

func sanitizeEnvironment(input []string, kubeconfig string) []string {
	blocked := []string{
		"KUBECONFIG=",
		"KUBERNETES_MASTER=",
		"AWS_",
		"AZURE_",
		"ARM_",
		"GOOGLE_",
		"GCP_",
		"CLOUDSDK_",
		"GITHUB_",
		"GH_",
		"GITLAB_",
		"SSH_",
		"DOCKER_CONFIG=",
		"DOCKER_CERT_PATH=",
		"DOCKER_CONTEXT=",
	}
	output := make([]string, 0, len(input)+1)
	for _, item := range input {
		key, _, _ := strings.Cut(item, "=")
		upperKey := strings.ToUpper(key)
		drop := false
		for _, prefix := range blocked {
			if strings.HasPrefix(item, prefix) {
				drop = true
				break
			}
		}
		if strings.Contains(upperKey, "TOKEN") ||
			strings.Contains(upperKey, "SECRET") ||
			strings.Contains(upperKey, "PASSWORD") ||
			strings.Contains(upperKey, "CREDENTIAL") ||
			strings.HasSuffix(upperKey, "_KEY") ||
			upperKey == "SSH_AUTH_SOCK" ||
			upperKey == "GIT_ASKPASS" {
			drop = true
		}
		if !drop {
			output = append(output, item)
		}
	}
	if kubeconfig != "" {
		output = append(output, "KUBECONFIG="+kubeconfig)
	}
	return output
}

func containsString(values []string, want string) bool {
	for _, value := range values {
		if value == want {
			return true
		}
	}
	return false
}

func compact(value string) string {
	return strings.Join(strings.Fields(value), " ")
}
