/*
Copyright 2020 PlanetScale Inc.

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

package update

import (
	"testing"

	"github.com/stretchr/testify/assert"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/equality"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

func TestTolerations(t *testing.T) {
	// Make sure we don't touch tolerations that were already there.
	val := []corev1.Toleration{
		{Key: "alreadyExists"},
	}
	want := []corev1.Toleration{
		{Key: "alreadyExists"},
		{Key: "newKey"},
	}

	Tolerations(&val, []corev1.Toleration{
		{Key: "newKey"},
	})

	if !equality.Semantic.DeepEqual(val, want) {
		t.Errorf("val = %#v; want %#v", val, want)
	}
}

func TestTopologySpreadConstraints(t *testing.T) {
	// Constraints that share a label selector but spread over different
	// topology keys are distinct, so all of them must be kept.
	selector := &metav1.LabelSelector{MatchLabels: map[string]string{"app": "vttablet"}}
	want := []corev1.TopologySpreadConstraint{
		{MaxSkew: 1, TopologyKey: "topology.kubernetes.io/zone", WhenUnsatisfiable: corev1.DoNotSchedule, LabelSelector: selector},
		{MaxSkew: 1, TopologyKey: "kubernetes.io/hostname", WhenUnsatisfiable: corev1.ScheduleAnyway, LabelSelector: selector},
	}

	tests := map[string][]corev1.TopologySpreadConstraint{
		"empty":      nil,
		"up to date": {want[0], want[1]},
	}
	for name, val := range tests {
		t.Run(name, func(t *testing.T) {
			TopologySpreadConstraints(&val, want)
			assert.Equal(t, want, val)
		})
	}
}

func TestTopologySpreadConstraintsReplacesMatchingEntry(t *testing.T) {
	selector := &metav1.LabelSelector{MatchLabels: map[string]string{"app": "vttablet"}}
	src := []corev1.TopologySpreadConstraint{
		{MaxSkew: 2, TopologyKey: "topology.kubernetes.io/zone", WhenUnsatisfiable: corev1.DoNotSchedule, LabelSelector: selector},
	}

	t.Run("older maxSkew", func(t *testing.T) {
		dst := []corev1.TopologySpreadConstraint{
			{MaxSkew: 1, TopologyKey: "topology.kubernetes.io/zone", WhenUnsatisfiable: corev1.DoNotSchedule, LabelSelector: selector},
		}
		TopologySpreadConstraints(&dst, src)
		assert.Equal(t, src, dst)
	})

	t.Run("selector changed", func(t *testing.T) {
		dst := []corev1.TopologySpreadConstraint{
			{
				MaxSkew:           2,
				TopologyKey:       "topology.kubernetes.io/zone",
				WhenUnsatisfiable: corev1.DoNotSchedule,
				LabelSelector:     &metav1.LabelSelector{MatchLabels: map[string]string{"app": "old"}},
			},
		}
		TopologySpreadConstraints(&dst, src)
		assert.Equal(t, src, dst)
	})
}

func TestTopologySpreadConstraintsKeepsExtraEntries(t *testing.T) {
	// The extra entry shares the selector and comes first, so matching by
	// selector alone would overwrite it.
	selector := &metav1.LabelSelector{MatchLabels: map[string]string{"app": "vttablet"}}
	extra := corev1.TopologySpreadConstraint{
		MaxSkew:           1,
		TopologyKey:       "kubernetes.io/hostname",
		WhenUnsatisfiable: corev1.ScheduleAnyway,
		LabelSelector:     selector,
	}
	src := []corev1.TopologySpreadConstraint{
		{MaxSkew: 2, TopologyKey: "topology.kubernetes.io/zone", WhenUnsatisfiable: corev1.DoNotSchedule, LabelSelector: selector},
	}
	dst := []corev1.TopologySpreadConstraint{
		extra,
		{MaxSkew: 1, TopologyKey: "topology.kubernetes.io/zone", WhenUnsatisfiable: corev1.DoNotSchedule, LabelSelector: selector},
	}

	TopologySpreadConstraints(&dst, src)

	assert.Equal(t, []corev1.TopologySpreadConstraint{extra, src[0]}, dst)
}

func TestTopologySpreadConstraintsKeepsMatchLabelKeysExpressions(t *testing.T) {
	// The kube-apiserver merges "<key> In [<value>]" into the selector of a
	// constraint that has matchLabelKeys, appending it after the selector's own
	// matchExpressions. The operator must not treat it as a diff.
	userExpr := metav1.LabelSelectorRequirement{
		Key:      "planetscale.com/component",
		Operator: metav1.LabelSelectorOpIn,
		Values:   []string{"vttablet"},
	}
	baseSelector := metav1.LabelSelector{
		MatchLabels:      map[string]string{"planetscale.com/cluster": "example"},
		MatchExpressions: []metav1.LabelSelectorRequirement{userExpr},
	}
	injected := metav1.LabelSelectorRequirement{
		Key:      "planetscale.com/shard",
		Operator: metav1.LabelSelectorOpIn,
		Values:   []string{"x-y"},
	}
	desired := func(maxSkew int32, keys []string) corev1.TopologySpreadConstraint {
		return corev1.TopologySpreadConstraint{
			MaxSkew:           maxSkew,
			TopologyKey:       "topology.kubernetes.io/zone",
			WhenUnsatisfiable: corev1.DoNotSchedule,
			LabelSelector:     baseSelector.DeepCopy(),
			MatchLabelKeys:    keys,
		}
	}
	live := func(c corev1.TopologySpreadConstraint) corev1.TopologySpreadConstraint {
		sel := baseSelector.DeepCopy()
		sel.MatchExpressions = append(sel.MatchExpressions, *injected.DeepCopy())
		c.LabelSelector = sel
		return c
	}

	t.Run("live selector with apiserver expression is unchanged", func(t *testing.T) {
		src := []corev1.TopologySpreadConstraint{desired(1, []string{"planetscale.com/shard"})}
		dst := []corev1.TopologySpreadConstraint{live(desired(1, []string{"planetscale.com/shard"}))}
		want := []corev1.TopologySpreadConstraint{live(desired(1, []string{"planetscale.com/shard"}))}

		TopologySpreadConstraints(&dst, src)

		assert.Equal(t, want, dst)
	})

	t.Run("other fields still update and src is not mutated", func(t *testing.T) {
		src := []corev1.TopologySpreadConstraint{desired(2, []string{"planetscale.com/shard"})}
		dst := []corev1.TopologySpreadConstraint{live(desired(1, []string{"planetscale.com/shard"}))}

		TopologySpreadConstraints(&dst, src)

		want := live(desired(2, []string{"planetscale.com/shard"}))
		assert.Equal(t, []corev1.TopologySpreadConstraint{want}, dst)
		assert.Equal(t, int32(2), dst[0].MaxSkew)
		assert.Equal(t, []metav1.LabelSelectorRequirement{userExpr}, src[0].LabelSelector.MatchExpressions)
	})

	t.Run("expression dropped when key leaves matchLabelKeys", func(t *testing.T) {
		src := []corev1.TopologySpreadConstraint{desired(1, nil)}
		dst := []corev1.TopologySpreadConstraint{live(desired(1, []string{"planetscale.com/shard"}))}

		TopologySpreadConstraints(&dst, src)

		assert.Equal(t, src, dst)
	})

	t.Run("expression for a key not in matchLabelKeys is replaced", func(t *testing.T) {
		// The live selector has an extra expression on a key that is not in
		// matchLabelKeys, so it must not be kept.
		other := desired(1, []string{"planetscale.com/shard"})
		other.LabelSelector.MatchExpressions = append(other.LabelSelector.MatchExpressions, metav1.LabelSelectorRequirement{
			Key:      "other",
			Operator: metav1.LabelSelectorOpIn,
			Values:   []string{"x"},
		})
		src := []corev1.TopologySpreadConstraint{desired(1, []string{"planetscale.com/shard"})}
		dst := []corev1.TopologySpreadConstraint{other}

		TopologySpreadConstraints(&dst, src)

		assert.Equal(t, src, dst)
	})

	t.Run("expression already in desired selector is not added twice", func(t *testing.T) {
		// The Pod does not have the label, so the apiserver adds nothing and
		// live equals desired. The desired selector already holds the same
		// expression, so it must not be appended again.
		withTier := func() corev1.TopologySpreadConstraint {
			c := desired(1, []string{"example.com/tier"})
			c.LabelSelector.MatchExpressions = append(c.LabelSelector.MatchExpressions, metav1.LabelSelectorRequirement{
				Key:      "example.com/tier",
				Operator: metav1.LabelSelectorOpIn,
				Values:   []string{"gold"},
			})
			return c
		}
		src := []corev1.TopologySpreadConstraint{withTier()}
		dst := []corev1.TopologySpreadConstraint{withTier()}

		TopologySpreadConstraints(&dst, src)

		assert.Equal(t, []corev1.TopologySpreadConstraint{withTier()}, dst)
	})
}
