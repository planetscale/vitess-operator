/*
Copyright 2026 PlanetScale Inc.

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

package vitesscluster

import (
	"errors"
	"fmt"
	"testing"

	"github.com/stretchr/testify/require"
	corev1 "k8s.io/api/core/v1"
	apilabels "k8s.io/apimachinery/pkg/labels"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"vitess.io/vitess/go/vt/topo"

	planetscalev2 "planetscale.dev/vitess-operator/pkg/apis/planetscale/v2"
	"planetscale.dev/vitess-operator/pkg/operator/names"
	"planetscale.dev/vitess-operator/test/integration/framework"
)

// TestInvalidDurabilityPolicy verifies that a keyspace whose durabilityPolicy
// is not a registered policy gets no keyspace record and no VitessShards, that
// both are created once the name is corrected, and that VitessShards that
// already exist are still updated while the name is invalid.
func TestInvalidDurabilityPolicy(t *testing.T) {
	ctx := t.Context()

	f := framework.NewFixture(ctx, t)
	defer f.TearDown()

	ns := "default"
	cluster := "test-durability-policy"
	keyspace := "keyspace1"
	vtkName := names.JoinWithConstraints(names.DefaultConstraints, cluster, keyspace)
	shardNames := []string{
		names.JoinWithConstraints(names.DefaultConstraints, cluster, keyspace, "x-80"),
		names.JoinWithConstraints(names.DefaultConstraints, cluster, keyspace, "80-x"),
		names.JoinWithConstraints(names.DefaultConstraints, cluster, keyspace, "x-x"),
	}
	shardListOpts := &client.ListOptions{
		Namespace: ns,
		LabelSelector: apilabels.SelectorFromSet(apilabels.Set{
			planetscalev2.ClusterLabel:  cluster,
			planetscalev2.KeyspaceLabel: keyspace,
		}),
	}

	vt := &planetscalev2.VitessCluster{}
	framework.MustDecodeYAML(basicVitessCluster, vt)
	// The dash is a typo. The registered policy is "semi_sync".
	vt.Spec.Keyspaces[0].DurabilityPolicy = "semi-sync"
	// Apply the later changes to the VitessCluster at once, and don't wait
	// for an external tool to release them.
	updateStrategyType := planetscalev2.ImmediateVitessClusterUpdateStrategyType
	vt.Spec.UpdateStrategy = &planetscalev2.VitessClusterUpdateStrategy{Type: &updateStrategyType}

	// Use the test etcd as an external lockserver, as TestTopology does, so
	// that the operator can reach the topology.
	params := &planetscalev2.VitessLockserverParams{
		Implementation: "etcd2",
		Address:        framework.EtcdURL(),
		RootPath:       fmt.Sprintf("/vitess/%s/", cluster),
	}
	vt.Spec.GlobalLockserver.External = params

	f.CreateVitessCluster(ns, cluster, vt)

	ts, err := topo.OpenServer(params.Implementation, params.Address, params.RootPath)
	require.NoError(t, err)
	defer ts.Close()

	// The status is written at the end of a reconcile, after the step that
	// creates the VitessShards.
	waitForKeyspaceReconciled(f, ns, vtkName)

	shards := &planetscalev2.VitessShardList{}
	require.NoError(t, f.Client().List(ctx, shards, shardListOpts))
	require.Empty(t, shards.Items, "VitessShards were created for a keyspace with an invalid durabilityPolicy")

	_, err = ts.GetKeyspace(ctx, keyspace)
	require.True(t, topo.IsErrType(err, topo.NoNode), "got err = %v; want no keyspace record", err)

	f.WaitFor("an InvalidSpec event on the VitessKeyspace", func() error {
		events := &corev1.EventList{}
		if err := f.Client().List(ctx, events, client.InNamespace(ns)); err != nil {
			return err
		}
		for i := range events.Items {
			event := &events.Items[i]
			if event.InvolvedObject.Kind == "VitessKeyspace" && event.InvolvedObject.Name == vtkName && event.Reason == "InvalidSpec" {
				return nil
			}
		}
		return errors.New("event not found")
	})

	// Correct the name. The keyspace record and the VitessShards are created.
	updateVitessCluster(f, ns, cluster, func(vt *planetscalev2.VitessCluster) {
		vt.Spec.Keyspaces[0].DurabilityPolicy = "semi_sync"
	})

	for _, shardName := range shardNames {
		f.MustGet(ns, shardName, &planetscalev2.VitessShard{})
	}
	waitForDurabilityPolicy(f, ts, keyspace, "semi_sync")

	// Break the name again and change a flag in the same update. The
	// VitessShards that exist get the flag, and the keyspace record keeps the
	// valid policy.
	updateVitessCluster(f, ns, cluster, func(vt *planetscalev2.VitessCluster) {
		vt.Spec.Keyspaces[0].DurabilityPolicy = "semi-sync"
		vt.Spec.ExtraVitessFlags = map[string]string{"durability-policy-test": "true"}
	})

	for _, shardName := range shardNames {
		f.WaitFor(fmt.Sprintf("VitessShard %v to get the new flag", shardName), func() error {
			vts := &planetscalev2.VitessShard{}
			if err := f.Client().Get(ctx, client.ObjectKey{Namespace: ns, Name: shardName}, vts); err != nil {
				return err
			}
			if got := vts.Spec.ExtraVitessFlags["durability-policy-test"]; got != "true" {
				return fmt.Errorf("extraVitessFlags = %v; want the new flag", vts.Spec.ExtraVitessFlags)
			}
			return nil
		})
	}
	waitForKeyspaceReconciled(f, ns, vtkName)
	waitForDurabilityPolicy(f, ts, keyspace, "semi_sync")
}

// waitForKeyspaceReconciled waits until the keyspace controller has finished
// a reconcile of the current generation of the VitessKeyspace.
func waitForKeyspaceReconciled(f *framework.Fixture, ns, name string) {
	f.WaitFor(fmt.Sprintf("VitessKeyspace %v to be reconciled", name), func() error {
		vtk := &planetscalev2.VitessKeyspace{}
		if err := f.Client().Get(f.Context(), client.ObjectKey{Namespace: ns, Name: name}, vtk); err != nil {
			return err
		}
		if vtk.Status.ObservedGeneration != vtk.Generation {
			return fmt.Errorf("observedGeneration = %v; want %v", vtk.Status.ObservedGeneration, vtk.Generation)
		}
		return nil
	})
}

// waitForDurabilityPolicy waits until the keyspace record in the topology has
// the given durability policy.
func waitForDurabilityPolicy(f *framework.Fixture, ts *topo.Server, keyspace, want string) {
	f.WaitFor(fmt.Sprintf("keyspace %v to have durability policy %q", keyspace, want), func() error {
		ki, err := ts.GetKeyspace(f.Context(), keyspace)
		if err != nil {
			return err
		}
		if ki.DurabilityPolicy != want {
			return fmt.Errorf("durability policy = %q; want %q", ki.DurabilityPolicy, want)
		}
		return nil
	})
}

// updateVitessCluster applies a change to the VitessCluster, retrying if the
// object was changed in the meantime.
func updateVitessCluster(f *framework.Fixture, ns, name string, change func(vt *planetscalev2.VitessCluster)) {
	f.WaitFor(fmt.Sprintf("VitessCluster %v to be updated", name), func() error {
		vt := &planetscalev2.VitessCluster{}
		if err := f.Client().Get(f.Context(), client.ObjectKey{Namespace: ns, Name: name}, vt); err != nil {
			return err
		}
		change(vt)
		return f.Client().Update(f.Context(), vt)
	})
}
