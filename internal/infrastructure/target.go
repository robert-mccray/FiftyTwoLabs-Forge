// Package infrastructure plans deployments to one dedicated local cluster. It
// never contacts or changes a cluster. See ADR 0004.
package infrastructure

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/netip"
	"os"
	"os/exec"
	"strings"
	"time"

	"github.com/robert-mccray/FiftyTwoLabs-Forge/internal/execution"
)

// Context is the only target Forge accepts. Kind gives this name to a cluster
// called forge-local. It is not configurable.
const Context = "kind-forge-local"

const (
	// The first start of kubectl can take over 10 seconds on a busy Windows computer.
	readTimeout = 45 * time.Second
	maxConfig   = 1 << 20
)

// Target is a checked cluster address.
type Target struct {
	Context string `json:"context"`
	Server  string `json:"server"`
}

type bounded struct{ buffer bytes.Buffer }

func (b *bounded) Write(p []byte) (int, error) {
	if len(p) > maxConfig-b.buffer.Len() {
		return 0, errors.New("output limit exceeded")
	}
	return b.buffer.Write(p)
}

// ReadTarget reads and checks the dedicated context. It runs one fixed command,
// which only reads local files, omits credentials and ignores the current context.
func ReadTarget(parent context.Context) (Target, error) {
	path, err := exec.LookPath("kubectl")
	if err != nil {
		return Target{}, errors.New("kubectl is required for deployment plans")
	}
	ctx, cancel := context.WithTimeout(parent, readTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, path, "config", "view", "--minify", "--context="+Context, "--output=json")
	// kubectl's own preferences file can change the defaults of its commands.
	cmd.Env = []string{"KUBECTL_KUBERC=false"}
	for _, pair := range os.Environ() {
		key, _, _ := strings.Cut(pair, "=")
		switch strings.ToUpper(key) {
		case "KUBECONFIG", "HOME", "USERPROFILE", "HOMEDRIVE", "HOMEPATH", "SYSTEMROOT", "WINDIR":
			cmd.Env = append(cmd.Env, pair)
		}
	}
	out := &bounded{}
	cmd.Stdout = out // stderr is not shown, because it can contain local details
	cmd.WaitDelay = time.Second
	if err := cmd.Run(); err != nil {
		if ctx.Err() != nil {
			return Target{}, fmt.Errorf("reading the cluster configuration: %w", ctx.Err())
		}
		return Target{}, fmt.Errorf("kubectl could not read context %s; create a Kind cluster named forge-local first", Context)
	}
	return parseTarget(out.buffer.Bytes())
}

// parseTarget accepts only what Kind writes. Any other setting, such as a proxy,
// disabled certificate checks or a credential plugin, is unknown and refused.
func parseTarget(raw []byte) (Target, error) {
	refuse := func(why string) (Target, error) {
		return Target{}, fmt.Errorf("context %s is not a dedicated local Kind cluster: %s", Context, why)
	}
	var config struct {
		Kind        string   `json:"kind"`
		APIVersion  string   `json:"apiVersion"`
		Current     string   `json:"current-context"`
		Preferences struct{} `json:"preferences"` // older versions of kubectl print it empty
		Clusters    []struct {
			Name    string          `json:"name"`
			Cluster json.RawMessage `json:"cluster"`
		} `json:"clusters"`
		Users []struct {
			Name string          `json:"name"`
			User json.RawMessage `json:"user"`
		} `json:"users"`
		Contexts []struct {
			Name    string          `json:"name"`
			Context json.RawMessage `json:"context"`
		} `json:"contexts"`
	}
	if err := execution.Decode(raw, &config); err != nil {
		return refuse("its configuration has unexpected settings or cannot be read")
	}
	// With --minify, kubectl reports the requested context as the current one.
	if config.Kind != "Config" || config.APIVersion != "v1" || config.Current != Context {
		return refuse("kubectl did not return the requested context")
	}
	if len(config.Clusters) != 1 || len(config.Users) != 1 || len(config.Contexts) != 1 {
		return refuse("it needs exactly one cluster, user and context")
	}
	var names struct {
		Cluster   string `json:"cluster"`
		User      string `json:"user"`
		Namespace string `json:"namespace"` // not used; plans name their own
	}
	if err := execution.Decode(config.Contexts[0].Context, &names); err != nil {
		return refuse("its context has unexpected settings")
	}
	for _, name := range []string{config.Contexts[0].Name, config.Clusters[0].Name, config.Users[0].Name, names.Cluster, names.User} {
		if name != Context {
			return refuse("its context, cluster and user must all have that name")
		}
	}
	var user struct {
		Certificate string `json:"client-certificate-data"`
		Key         string `json:"client-key-data"`
	}
	if err := execution.Decode(config.Users[0].User, &user); err != nil || user.Certificate == "" || user.Key == "" {
		return refuse("its user must have only a client certificate and key")
	}
	var cluster struct {
		Server    string `json:"server"`
		Authority string `json:"certificate-authority-data"`
	}
	if err := execution.Decode(config.Clusters[0].Cluster, &cluster); err != nil || cluster.Authority == "" {
		return refuse("its cluster must have only a server and a certificate authority")
	}
	if !localServer(cluster.Server) {
		return refuse("its server must use https on a loopback address")
	}
	return Target{Context: Context, Server: cluster.Server}, nil
}

// localServer accepts only https://<loopback IP address>:<port>, so a path, a
// query or a user name is refused too.
func localServer(server string) bool {
	host, https := strings.CutPrefix(server, "https://")
	address, err := netip.ParseAddrPort(host)
	return https && err == nil && address.Addr().IsLoopback() && address.Port() != 0 && host == address.String()
}
