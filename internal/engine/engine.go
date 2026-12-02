// Copyright 2026 The KubeStack Authors. All rights reserved.

// Package engine defines the lifecycle engine boundary. Implementations: rancher/, fake/.
package engine

import (
	"context"
	"errors"

	"kubestack.dev/kubestack/internal/domain"
)

var (
	ErrNotFound = errors.New("not found")
	ErrConflict = errors.New("cluster already exists")
	ErrNotReady = errors.New("not ready yet")
)

type Engine interface {
	ListClusters(ctx context.Context) ([]domain.Cluster, error)
	GetCluster(ctx context.Context, id string) (domain.Cluster, error)
	CreateCluster(ctx context.Context, req domain.CreateRequest) (domain.Cluster, error)
	ImportCluster(ctx context.Context, req domain.ImportRequest) (domain.Cluster, error)
	// Registration returns ErrNotReady until the engine has issued a join token for the cluster.
	// Registration's roles are already validated by domain.JoinRoles (nil for attached clusters).
	Registration(ctx context.Context, id string, roles []string) (domain.Registration, error)
	UpgradeCluster(ctx context.Context, id, kubernetesVersion string) error
	DeleteCluster(ctx context.Context, id string) error
	Snapshots(ctx context.Context, id string) ([]domain.Snapshot, error)
	CreateSnapshot(ctx context.Context, id string) error
	// SetSnapshotSchedule sets recurring etcd snapshots; the cluster reports it as SnapshotSchedule.
	SetSnapshotSchedule(ctx context.Context, id string, s domain.SnapshotSchedule) error
	// RestoreSnapshot restores etcd only; the cluster's configuration and version are kept.
	RestoreSnapshot(ctx context.Context, id, snapshot string) error
	Nodes(ctx context.Context, id string) ([]domain.Node, error)
	RemoveNode(ctx context.Context, id, node string) error
	// Access returns the API server addresses and CA (no credentials); ErrNotReady until nodes exist.
	Access(ctx context.Context, id string) (domain.Access, error)
}
