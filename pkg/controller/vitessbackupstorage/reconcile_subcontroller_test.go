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

package vitessbackupstorage

import (
	"testing"

	"github.com/stretchr/testify/require"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/utils/ptr"

	"planetscale.dev/vitess-operator/pkg/operator/desiredstatehash"
)

func TestSetSubcontrollerMetricsPort(t *testing.T) {
	metricsPort := corev1.ContainerPort{Name: "metrics", ContainerPort: 8383, Protocol: corev1.ProtocolTCP}

	t.Run("adds the named port", func(t *testing.T) {
		container := &corev1.Container{}
		setSubcontrollerMetricsPort(container)
		require.Equal(t, []corev1.ContainerPort{metricsPort}, container.Ports)
	})

	t.Run("replaces a forked port with the same name or number", func(t *testing.T) {
		container := &corev1.Container{Ports: []corev1.ContainerPort{
			{Name: "http", ContainerPort: 8080},
			{Name: "http-metrics", ContainerPort: 8383},
			{Name: "metrics", ContainerPort: 9090},
		}}
		setSubcontrollerMetricsPort(container)
		require.Equal(t, []corev1.ContainerPort{{Name: "http", ContainerPort: 8080}, metricsPort}, container.Ports)
	})
}

func TestUpdateSubcontrollerPodRecreatesWhenSecurityContextLosesAField(t *testing.T) {
	// The subcontroller forks the operator Pod's spec, so it inherits the
	// operator container's securityContext. The merge keeps fields the desired
	// context leaves unset, so a field the operator Deployment drops must
	// change the desired-state hash, or the Pod would keep it.
	withPrivileged := &corev1.SecurityContext{Privileged: ptr.To(true), RunAsUser: ptr.To(int64(0))}
	without := &corev1.SecurityContext{}

	hashFor := func(desired *corev1.SecurityContext) string {
		live := &corev1.Pod{
			ObjectMeta: metav1.ObjectMeta{Annotations: map[string]string{}},
			Spec: corev1.PodSpec{Containers: []corev1.Container{
				{Name: "vitess-operator", SecurityContext: withPrivileged.DeepCopy()},
			}},
		}
		updateSubcontrollerPod(live, &corev1.PodSpec{Containers: []corev1.Container{
			{Name: "vitess-operator", SecurityContext: desired.DeepCopy()},
		}})
		return live.Annotations[desiredstatehash.Annotation]
	}

	require.NotEqual(t, hashFor(withPrivileged), hashFor(without),
		"the desired-state hash must change so the Pod is recreated")
	require.NotEqual(t, hashFor(withPrivileged), hashFor(nil),
		"the desired-state hash must change when the context is dropped entirely")
}
