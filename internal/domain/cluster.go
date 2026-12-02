// Copyright 2026 The KubeStack Authors. All rights reserved.

// Package domain holds the engine-neutral KubeStack model.
package domain

import (
	"fmt"
	"regexp"
	"strings"
	"time"
)

type Tier string

const (
	TierProvisioned Tier = "provisioned"
	TierHosted      Tier = "hosted" // EKS/AKS/GKE
	TierAttached    Tier = "attached"
)

type UpgradeOwner string

const (
	OwnerKubeStack UpgradeOwner = "kubestack"
	OwnerRancher   UpgradeOwner = "rancher" // the lifecycle engine drives the version
	OwnerCloud     UpgradeOwner = "cloud"
	OwnerNone      UpgradeOwner = "none"
)

type Operation string

const (
	OpUpgrade  Operation = "upgrade"
	OpDelete   Operation = "delete"
	OpRegister Operation = "register" // join nodes (provisioned) or connect the cluster agent (attached)
	OpSnapshot Operation = "snapshot" // take an etcd snapshot
	OpRestore  Operation = "restore"  // restore etcd from a snapshot (destructive)
	OpRemove   Operation = "removeNode"
	OpAccess   Operation = "access"           // direct API access with the user's own identity
	OpSchedule Operation = "snapshotSchedule" // set recurring etcd snapshots
)

var Operations = []Operation{OpUpgrade, OpDelete, OpRegister, OpSnapshot, OpRestore, OpRemove, OpAccess, OpSchedule}

type Cluster struct {
	ID                string       `json:"id"`
	Name              string       `json:"name"`
	Tier              Tier         `json:"tier"`
	UpgradeOwner      UpgradeOwner `json:"upgradeOwner"`
	KubernetesVersion string       `json:"kubernetesVersion"`
	Ready             bool         `json:"ready"`
	// SnapshotSchedule is nil when the engine's default applies.
	SnapshotSchedule *SnapshotSchedule `json:"snapshotSchedule,omitempty"`
}

type SnapshotSchedule struct {
	Cron      string `json:"cron"`
	Retention int    `json:"retention"` // snapshots kept per node
}

var cronField = regexp.MustCompile(`^[0-9*/,-]+$`)

// Validate checks the shape only; the engine is the authority on cron semantics.
func (s SnapshotSchedule) Validate() error {
	f := strings.Fields(s.Cron)
	if len(f) != 5 || strings.Join(f, " ") != s.Cron {
		return fmt.Errorf("cron must be 5 space-separated fields (minute hour day month weekday), e.g. \"0 */6 * * *\"")
	}
	for _, x := range f {
		if !cronField.MatchString(x) {
			return fmt.Errorf("cron field %q may only contain digits and * / , -", x)
		}
	}
	if s.Retention < 1 || s.Retention > 1000 {
		return fmt.Errorf("retention must be between 1 and 1000 snapshots")
	}
	return nil
}

// Allowed is the single capability gate: the API enforces it and the UI shows its reason.
func (c Cluster) Allowed(op Operation) (bool, string) {
	if op == OpRegister {
		if c.Tier == TierHosted {
			return false, "hosted clusters' nodes are managed by the cloud provider"
		}
		return true, ""
	}
	// Deleting an attached cluster only disconnects it (the engine removes its agent); the cluster survives.
	if op == OpDelete && c.Tier == TierAttached {
		return true, ""
	}
	if op == OpUpgrade && c.Tier == TierAttached && c.UpgradeOwner == OwnerRancher {
		// The engine could upgrade it, but the mandatory pre-flight needs an etcd snapshot, and the
		// engine records snapshots only for clusters it provisioned.
		return false, "the lifecycle engine manages this imported cluster's version, but upgrade pre-flight requires an etcd snapshot, which is not visible for imported clusters"
	}
	if op == OpAccess && c.Tier != TierProvisioned {
		return false, "KubeStack configures identity only on clusters it provisions; use the cluster's own access setup"
	}
	if c.Tier != TierProvisioned {
		return false, fmt.Sprintf("%s clusters do not support %s from KubeStack", c.Tier, op)
	}
	switch op {
	case OpDelete, OpSnapshot, OpRestore, OpRemove, OpAccess, OpSchedule:
		return true, ""
	case OpUpgrade:
		switch c.UpgradeOwner {
		case OwnerRancher:
			return true, ""
		case OwnerKubeStack:
			return false, "KubeStack-driven upgrades (System Upgrade Controller) are not implemented yet"
		default:
			return false, fmt.Sprintf("Kubernetes version is managed by %q", c.UpgradeOwner)
		}
	}
	return false, "unknown operation"
}

type CreateRequest struct {
	Name              string `json:"name"`
	KubernetesVersion string `json:"kubernetesVersion"`
	// OIDC is set by the server from its own configuration, never from the request body.
	OIDC *ClusterOIDC `json:"-"`
}

// ClusterOIDC makes a cluster's API server trust the organisation's IdP so people use their own
// identity downstream (rule 16). Usernames and groups get the "oidc:" prefix inside the cluster.
type ClusterOIDC struct {
	IssuerURL   string `json:"issuerURL"`
	ClientID    string `json:"clientID"`
	GroupsClaim string `json:"-"`
	AdminGroup  string `json:"-"` // bound to cluster-admin as "oidc:<group>"
	CAPEM       []byte `json:"-"` // IdP CA for the API server; empty = node OS trust store
}

const OIDCPrefix = "oidc:"

// Access is how a person reaches a cluster's API directly with their own IdP token. No credentials.
type Access struct {
	Servers                  []string     `json:"servers"`
	CertificateAuthorityData string       `json:"certificateAuthorityData"` // base64 PEM, may be empty
	OIDC                     *ClusterOIDC `json:"oidc"`
}

var dnsLabel = regexp.MustCompile(`^[a-z0-9]([-a-z0-9]{0,61}[a-z0-9])?$`)

func validName(n string) error {
	if !dnsLabel.MatchString(n) {
		return fmt.Errorf("name must be a DNS-1123 label (lowercase alphanumerics and '-', max 63)")
	}
	return nil
}

func (r CreateRequest) Validate(versions []string) error {
	if err := validName(r.Name); err != nil {
		return err
	}
	for _, v := range versions {
		if v == r.KubernetesVersion {
			return nil
		}
	}
	return fmt.Errorf("kubernetesVersion %q is not in the release catalog", r.KubernetesVersion)
}

// ImportRequest attaches an existing CNCF-conformant cluster.
type ImportRequest struct {
	Name string `json:"name"`
}

func (r ImportRequest) Validate() error { return validName(r.Name) }

// TokenPlaceholder appears literally in Registration.Command where the join token goes.
const TokenPlaceholder = "{token}"

// NodeRoles in canonical order. A provisioned cluster's first node needs etcd and controlplane.
var NodeRoles = []string{"etcd", "controlplane", "worker"}

// JoinRoles validates the roles a new node joins a cluster with, in canonical order. Empty means
// every role on a provisioned cluster; an attached cluster's nodes are not joined through us.
func JoinRoles(tier Tier, roles []string) ([]string, error) {
	if tier != TierProvisioned {
		if len(roles) > 0 {
			return nil, fmt.Errorf("node roles apply only to provisioned clusters")
		}
		return nil, nil
	}
	if len(roles) == 0 {
		return append([]string(nil), NodeRoles...), nil // callers must not alias the package var
	}
	var out []string
	for _, r := range NodeRoles {
		n := 0
		for _, x := range roles {
			if x == r {
				n++
			}
		}
		if n > 1 {
			return nil, fmt.Errorf("node role %q given twice", r)
		}
		if n == 1 {
			out = append(out, r)
		}
	}
	if len(out) != len(roles) {
		return nil, fmt.Errorf("node roles must be among %s", strings.Join(NodeRoles, ", "))
	}
	return out, nil
}

// Registration tells an operator how to join nodes (provisioned) or connect an existing cluster
// (attached). The token itself never passes through KubeStack (rule 15): it stays in the referenced
// Kubernetes Secret, which the operator reads with their own credentials.
type Registration struct {
	Command string    `json:"command"`
	Token   SecretRef `json:"token"`
}

type SecretRef struct {
	Namespace string `json:"namespace"`
	Name      string `json:"name"`
	Key       string `json:"key"`
}

type Snapshot struct {
	Name       string    `json:"name"`
	CreatedAt  time.Time `json:"createdAt"`
	Successful bool      `json:"successful"`
}

type Node struct {
	Name  string   `json:"name"`
	Ready bool     `json:"ready"`
	Roles []string `json:"roles"` // etcd, controlplane, worker
}

// RemovalBlocked refuses removing a node that would leave the cluster without a ready control
// plane or without etcd quorum. Only Ready nodes count as surviving members: removing a healthy
// etcd member while another is down can drop the remainder below quorum.
func RemovalBlocked(nodes []Node, name string) string {
	var target *Node
	members, ready := map[string]int{}, map[string]int{} // per role, excluding the target
	for i, n := range nodes {
		if n.Name == name {
			target = &nodes[i]
			continue
		}
		for _, r := range n.Roles {
			members[r]++
			if n.Ready {
				ready[r]++
			}
		}
	}
	if target == nil {
		return "node not found in this cluster"
	}
	for _, r := range target.Roles {
		if r != "etcd" && r != "controlplane" {
			continue
		}
		if ready[r] == 0 {
			return "refusing to remove the last ready " + r + " node"
		}
		if r == "etcd" && ready[r] <= members[r]/2 {
			return fmt.Sprintf("removing would leave etcd without quorum (%d of %d remaining members ready)", ready[r], members[r])
		}
	}
	return ""
}
