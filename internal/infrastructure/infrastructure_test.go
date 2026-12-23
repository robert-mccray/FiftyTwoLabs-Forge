package infrastructure

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// What kubectl v1.38 prints for a synthetic Kind configuration.
const kind = `{"kind":"Config","apiVersion":"v1",
"clusters":[{"name":"kind-forge-local","cluster":{"server":"https://127.0.0.1:41234","certificate-authority-data":"DATA+OMITTED"}}],
"users":[{"name":"kind-forge-local","user":{"client-certificate-data":"DATA+OMITTED","client-key-data":"DATA+OMITTED"}}],
"contexts":[{"name":"kind-forge-local","context":{"cluster":"kind-forge-local","user":"kind-forge-local"}}],
"current-context":"kind-forge-local"}`

func TestParseTarget(t *testing.T) {
	const address = "https://127.0.0.1:41234"
	for what, raw := range map[string]string{
		"as Kind writes it": kind,
		"IPv6 loopback":     strings.Replace(kind, address, "https://[::1]:41234", 1),
		"older kubectl":     strings.Replace(kind, `"clusters"`, `"preferences":{},"clusters"`, 1),
		"default namespace": strings.Replace(kind, `"context":{`, `"context":{"namespace":"sample",`, 1),
	} {
		if target, err := parseTarget([]byte(raw)); err != nil || target.Context != Context || !strings.Contains(raw, target.Server) {
			t.Errorf("%s: %+v, %v", what, target, err)
		}
	}

	swap := func(old, new string) string { return strings.Replace(kind, old, new, 1) }
	cluster := func(extra string) string { return swap(`"cluster":{"server"`, `"cluster":{`+extra+`,"server"`) }
	user := func(extra string) string { return swap(`"user":{"client-cert`, `"user":{`+extra+`,"client-cert`) }
	for what, raw := range map[string]string{
		"empty output":         "",
		"not JSON":             "error",
		"no entries":           `{"clusters":null,"users":null,"contexts":null}`,
		"duplicate clusters":   swap(`"users":[`, `"clusters":[],"users":[`),
		"misspelled key":       swap(`"users":`, `"Users":`),
		"unknown setting":      swap(`"users":[`, `"extensions":[],"users":[`),
		"unknown on an entry":  swap(`"users":[{`, `"users":[{"extra":true,`),
		"preferences set":      swap(`"users":[`, `"preferences":{"colors":true},"users":[`),
		"other kind":           swap(`"Config"`, `"List"`),
		"other version":        swap(`"v1"`, `"v2"`),
		"other current":        swap(`"current-context":"kind-forge-local"`, `"current-context":"production"`),
		"other context":        swap(`"contexts":[{"name":"kind-forge-local"`, `"contexts":[{"name":"production"`),
		"other cluster":        swap(`"clusters":[{"name":"kind-forge-local"`, `"clusters":[{"name":"production"`),
		"other user":           swap(`"users":[{"name":"kind-forge-local"`, `"users":[{"name":"admin"`),
		"context to cluster":   swap(`"cluster":"kind-forge-local"`, `"cluster":"production"`),
		"context to user":      swap(`"user":"kind-forge-local"`, `"user":"admin"`),
		"two clusters":         swap(`"clusters":[`, `"clusters":[{"name":"production","cluster":{"server":"https://10.0.0.1:6443"}},`),
		"plain http":           swap("https:", "http:"),
		"remote address":       swap("127.0.0.1", "10.0.0.1"),
		"any address":          swap("127.0.0.1", "0.0.0.0"),
		"host name":            swap("127.0.0.1", "localhost"),
		"loopback look-alike":  swap("127.0.0.1", "127.0.0.1.example.com"),
		"loopback as a user":   swap("127.0.0.1:41234", "127.0.0.1:41234@10.0.0.1:6443"),
		"no port":              swap(address, "https://127.0.0.1"),
		"path":                 swap(address, address+"/clusters/production"),
		"query":                swap(address, address+"?cluster=production"),
		"certificates ignored": cluster(`"insecure-skip-tls-verify":true`),
		"proxy":                cluster(`"proxy-url":"http://10.0.0.1:3128"`),
		"other server name":    cluster(`"tls-server-name":"production"`),
		"no authority":         swap(`,"certificate-authority-data":"DATA+OMITTED"`, ""),
		"token":                user(`"token":"REDACTED"`),
		"credential command":   user(`"exec":{"command":"login","apiVersion":"client.authentication.k8s.io/v1"}`),
		"credential plugin":    user(`"auth-provider":{"name":"oidc"}`),
		"impersonation":        user(`"as":"admin"`),
		"no certificate":       swap(`"client-certificate-data":"DATA+OMITTED",`, ""),
	} {
		if raw == kind {
			t.Fatalf("%s: test did not change the configuration", what)
		}
		if target, err := parseTarget([]byte(raw)); err == nil {
			t.Errorf("%s accepted: %+v", what, target)
		}
	}
}

func TestMissingKubectl(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	if _, err := ReadTarget(context.Background()); err == nil || !strings.Contains(err.Error(), "kubectl is required") {
		t.Errorf("got %v", err)
	}
}

// Uses the real kubectl where there is one, with a synthetic configuration
// only. It contacts no cluster.
func TestRealKubectl(t *testing.T) {
	if _, err := exec.LookPath("kubectl"); err != nil {
		t.Skip("kubectl is not installed")
	}
	config := func(entry string) string {
		return `{"kind":"Config","apiVersion":"v1","current-context":"production",
"clusters":[{"name":"production","cluster":{"server":"https://10.0.0.1:6443"}},{"name":"kind-forge-local","cluster":{` + entry + `"certificate-authority-data":"Zm9v"}}],
"users":[{"name":"production","user":{"token":"synthetic"}},{"name":"kind-forge-local","user":{"client-certificate-data":"Zm9v","client-key-data":"Zm9v"}}],
"contexts":[{"name":"production","context":{"cluster":"production","user":"production"}},{"name":"kind-forge-local","context":{"cluster":"kind-forge-local","user":"kind-forge-local"}}]}`
	}
	path := filepath.Join(t.TempDir(), "config")
	t.Setenv("KUBECONFIG", path)
	const local = `"server":"https://127.0.0.1:41234",`
	// Each refusal must have its own reason, so that a slow kubectl cannot pass
	// for a correct refusal.
	read := func(what, want string) {
		t.Helper()
		begun := time.Now()
		target, err := ReadTarget(context.Background())
		t.Logf("%s: kubectl took %s", what, time.Since(begun))
		if want == "" && (err != nil || target.Server != "https://127.0.0.1:41234") {
			t.Errorf("%s: %+v, %v", what, target, err)
		}
		if want != "" && (err == nil || !strings.Contains(err.Error(), want)) {
			t.Errorf("%s: %+v, %v; want %q", what, target, err, want)
		}
	}
	for _, tc := range []struct{ what, entry, want string }{
		{"local cluster that is not the current one", local, ""},
		{"remote address", `"server":"https://10.0.0.1:6443",`, "loopback"},
		{"proxy", local + `"proxy-url":"http://10.0.0.1:3128",`, "only a server and a certificate authority"},
	} {
		if err := os.WriteFile(path, []byte(config(tc.entry)), 0600); err != nil {
			t.Fatal(err)
		}
		read(tc.what, tc.want)
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	read("missing configuration", "could not read context")
}

func TestPlan(t *testing.T) {
	target := Target{Context: Context, Server: "https://127.0.0.1:41234"}
	hash, now := strings.Repeat("a", 64), time.Date(2026, 1, 2, 3, 4, 5, 6, time.UTC)
	make := func(service, fingerprint string, target Target, now time.Time) string {
		t.Helper()
		plan, err := NewPlan(service, fingerprint, target, now)
		if err != nil {
			t.Fatal(err)
		}
		id, err := plan.ID()
		if err != nil {
			t.Fatal(err)
		}
		return id
	}
	id := make("sample-api", hash, target, now)
	if again := make("sample-api", hash, target, now); again != id {
		t.Error("the same input gave another ID")
	}
	seen := map[string]bool{id: true}
	for what, other := range map[string]string{
		"service": make("other-api", hash, target, now),
		"digest":  make("sample-api", strings.Repeat("b", 64), target, now),
		"server":  make("sample-api", hash, Target{Context: Context, Server: "https://127.0.0.1:5"}, now),
		"time":    make("sample-api", hash, target, now.Add(time.Second)),
	} {
		if seen[other] {
			t.Errorf("changing the %s did not change the ID", what)
		}
		seen[other] = true
	}

	for what, bad := range map[string]struct {
		service, fingerprint string
		target               Target
	}{
		"service":         {"../x", hash, target},
		"trailing hyphen": {"sample-", hash, target},
		"long name":       {strings.Repeat("a", 58), hash, target},
		"digest":          {"sample-api", "main", target},
		"context":         {"sample-api", hash, Target{Context: "production", Server: target.Server}},
		"no server":       {"sample-api", hash, Target{Context: Context}},
		"remote server":   {"sample-api", hash, Target{Context: Context, Server: "https://10.0.0.1:6443"}},
	} {
		if _, err := NewPlan(bad.service, bad.fingerprint, bad.target, now); err == nil {
			t.Errorf("invalid %s accepted", what)
		}
	}
}

// The security settings are the point of a fixed template, so a change to them
// must be deliberate.
func TestResourcesAreRestricted(t *testing.T) {
	plan, err := NewPlan(strings.Repeat("a", 57), strings.Repeat("a", 64), Target{Context: Context, Server: "https://127.0.0.1:1"}, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(plan.Resources)
	if err != nil {
		t.Fatal(err)
	}
	var resources []struct {
		Kind     string
		Metadata struct {
			Name, Namespace string
			Labels          map[string]string
		}
		Spec json.RawMessage
	}
	if err := json.Unmarshal(raw, &resources); err != nil {
		t.Fatal(err)
	}
	if len(resources) != 3 || resources[0].Kind != "Namespace" || resources[1].Kind != "Deployment" || resources[2].Kind != "Service" {
		t.Fatalf("resources: %s", raw)
	}
	namespace := resources[0].Metadata
	if len(namespace.Name) > 63 || namespace.Labels["pod-security.kubernetes.io/enforce"] != "restricted" {
		t.Errorf("namespace: %+v", namespace)
	}
	for _, r := range resources {
		if r.Metadata.Labels["app.kubernetes.io/managed-by"] != "forge" || (r.Kind != "Namespace" && r.Metadata.Namespace != namespace.Name) {
			t.Errorf("%s: %+v", r.Kind, r.Metadata)
		}
	}
	deployment := string(resources[1].Spec)
	for _, want := range []string{
		`"imagePullPolicy":"Never"`, `"runAsNonRoot":true`, `"readOnlyRootFilesystem":true`, `"allowPrivilegeEscalation":false`,
		`"capabilities":{"drop":["ALL"]}`, `"automountServiceAccountToken":false`, `"seccompProfile":{"type":"RuntimeDefault"}`, `"limits":{`,
	} {
		if !strings.Contains(deployment, want) {
			t.Errorf("deployment lacks %s", want)
		}
	}
	for _, never := range []string{"hostPath", "hostNetwork", "hostPID", "hostPort", "privileged", "volumes"} {
		if strings.Contains(deployment, never) {
			t.Errorf("deployment has %s", never)
		}
	}
	if !strings.Contains(string(resources[2].Spec), `"type":"ClusterIP"`) {
		t.Errorf("service: %s", resources[2].Spec)
	}
}
