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

package vitesskeyspace

import (
	"testing"

	"github.com/stretchr/testify/require"

	planetscalev2 "planetscale.dev/vitess-operator/pkg/apis/planetscale/v2"
)

// TestCheckDurabilityPolicy verifies that only an empty durabilityPolicy or
// the exact name of a registered policy is accepted.
func TestCheckDurabilityPolicy(t *testing.T) {
	testCases := []struct {
		durabilityPolicy string
		wantErr          string
	}{
		{durabilityPolicy: ""},
		{durabilityPolicy: "none"},
		{durabilityPolicy: "semi_sync"},
		{durabilityPolicy: "cross_cell"},
		{durabilityPolicy: "semi-sync", wantErr: `durabilityPolicy "semi-sync" is not a registered durability policy`},
		{durabilityPolicy: "Semi_Sync", wantErr: `durabilityPolicy "Semi_Sync" is not a registered durability policy`},
		{durabilityPolicy: " semi_sync", wantErr: `durabilityPolicy " semi_sync" is not a registered durability policy`},
	}

	for _, tc := range testCases {
		t.Run(tc.durabilityPolicy, func(t *testing.T) {
			r := &reconcileHandler{
				vtk: &planetscalev2.VitessKeyspace{
					Spec: planetscalev2.VitessKeyspaceSpec{
						VitessKeyspaceTemplate: planetscalev2.VitessKeyspaceTemplate{
							DurabilityPolicy: tc.durabilityPolicy,
						},
					},
				},
			}

			err := r.checkDurabilityPolicy()

			if tc.wantErr == "" {
				require.NoError(t, err)
				return
			}
			require.EqualError(t, err, tc.wantErr)
		})
	}
}
