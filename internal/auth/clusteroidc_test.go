// Copyright 2026 The KubeStack Authors. All rights reserved.

package auth

import (
	"os"
	"path/filepath"
	"testing"
)

func TestClusterOIDCFromEnv(t *testing.T) {
	t.Setenv("KUBESTACK_OIDC_ISSUER", "")
	if c, err := ClusterOIDCFromEnv("admins"); c != nil || err != nil {
		t.Fatalf("no issuer must mean no cluster OIDC, got %+v %v", c, err)
	}

	ca := filepath.Join(t.TempDir(), "ca.pem")
	if err := os.WriteFile(ca, []byte("-----BEGIN CERTIFICATE-----"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("KUBESTACK_OIDC_ISSUER", "https://idp.example")
	t.Setenv("KUBESTACK_OIDC_CLIENT_ID", "portal")
	t.Setenv("KUBESTACK_OIDC_GROUPS_CLAIM", "")
	t.Setenv("KUBESTACK_OIDC_CLI_CLIENT_ID", "")
	t.Setenv("KUBESTACK_OIDC_CA_FILE", "")
	c, err := ClusterOIDCFromEnv("admins")
	if err != nil || c.IssuerURL != "https://idp.example" || c.ClientID != "portal" || c.GroupsClaim != "groups" ||
		c.AdminGroup != "admins" || c.CAPEM != nil {
		t.Fatalf("defaults: %+v %v", c, err)
	}

	t.Setenv("KUBESTACK_OIDC_GROUPS_CLAIM", "roles")
	t.Setenv("KUBESTACK_OIDC_CLI_CLIENT_ID", "kubectl") // the cluster trusts the public CLI client
	t.Setenv("KUBESTACK_OIDC_CA_FILE", ca)
	c, err = ClusterOIDCFromEnv("admins")
	if err != nil || c.ClientID != "kubectl" || c.GroupsClaim != "roles" || string(c.CAPEM) != "-----BEGIN CERTIFICATE-----" {
		t.Fatalf("overrides: %+v %v", c, err)
	}

	// A configured but unreadable CA must fail rather than silently fall back to the node trust store.
	t.Setenv("KUBESTACK_OIDC_CA_FILE", filepath.Join(t.TempDir(), "missing.pem"))
	if _, err := ClusterOIDCFromEnv("admins"); err == nil {
		t.Fatal("missing CA file accepted")
	}
}
