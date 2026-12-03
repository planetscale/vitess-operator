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

package controllermanager

import (
	"strings"
	"sync"
	"testing"

	"github.com/spf13/pflag"
	corev1 "k8s.io/api/core/v1"

	planetscalev2 "planetscale.dev/vitess-operator/pkg/apis/planetscale/v2"
	"planetscale.dev/vitess-operator/pkg/operator/vitessbackup"
)

var initFlagsOnce sync.Once

// initFlags runs InitFlags once per test binary, since registering its flags twice panics.
func initFlags() {
	initFlagsOnce.Do(InitFlags)
}

func TestInitFlagsExposesTLSFlags(t *testing.T) {
	initFlags()

	tlsFlags := []string{
		"tablet-manager-grpc-ca",
		"tablet-manager-grpc-cert",
		"tablet-manager-grpc-key",
		"tablet-manager-grpc-crl",
		"tablet-manager-grpc-server-name",
		"topo-global-server-address",
		"topo-etcd-tls-ca",
		"topo-etcd-tls-cert",
		"topo-etcd-tls-key",
	}
	for _, name := range tlsFlags {
		for _, variant := range []string{name, strings.ReplaceAll(name, "-", "_")} {
			if pflag.CommandLine.Lookup(variant) == nil {
				t.Errorf("flag --%s is not registered on the operator command line", variant)
			}
		}
	}

	for _, name := range []string{"logtostderr", "v"} {
		if pflag.CommandLine.Lookup(name) == nil {
			t.Errorf("klog flag --%s is not registered on the operator command line", name)
		}
	}
}

// TestInitFlagsRegistersBackupStorageFlags checks that the operator accepts
// every backup storage flag that it passes to the backup subcontroller.
func TestInitFlagsRegistersBackupStorageFlags(t *testing.T) {
	initFlags()

	locations := map[string]*planetscalev2.VitessBackupLocation{
		"s3": {S3: &planetscalev2.S3BackupLocation{
			Region: "us-east-1", Bucket: "b", Endpoint: "https://s3.example.com", MinPartSize: 5 * 1024 * 1024,
		}},
		"gcs":    {GCS: &planetscalev2.GCSBackupLocation{Bucket: "b"}},
		"azblob": {Azblob: &planetscalev2.AzblobBackupLocation{Account: "a", Container: "c"}},
		"ceph":   {Ceph: &planetscalev2.CephBackupLocation{AuthSecret: planetscalev2.SecretSource{Name: "ceph", Key: "conf"}}},
		"file":   {Volume: &corev1.VolumeSource{EmptyDir: &corev1.EmptyDirVolumeSource{}}},
	}
	for name, location := range locations {
		t.Run(name, func(t *testing.T) {
			for flagName := range vitessbackup.StorageFlags(location, "example") {
				if pflag.CommandLine.Lookup(flagName) == nil {
					t.Errorf("flag --%s is not registered", flagName)
				}
			}
		})
	}
}
