#!/bin/bash

set -euo pipefail

# This script downloads etcd and Kubernetes binaries that are
# used as part of the integration test environment,
# and places them in tools/_bin/.
#
# The integration test framework expects these binaries to be found in the PATH.

# Provides KUBERNETES_RELEASE_URL, verify_checksum and install_kubectl.
source "${BASH_SOURCE%/*}/install-kubectl.sh"

# This is the kube-apiserver version to test against.
KUBE_VERSION="${KUBECTL_VERSION}"
KUBE_APISERVER_SHA256="a170577ea20f8c37a522114a259c36ec4ed397482d8f282c265248dedf2216c3"

# This should be the etcd version downloaded by kubernetes/hack/lib/etcd.sh
# as of the above Kubernetes version.
ETCD_VERSION="${ETCD_VERSION:-v3.5.17}"
ETCD_SHA256="${ETCD_SHA256:-eff6ac621d41711085d0f38fab17d8fa3705f6326c3ff11301a1f5a71fc94edd}"
ETCD_RELEASE_URL="${ETCD_RELEASE_URL:-https://github.com/coreos/etcd/releases/download}"

DIR="${BASH_SOURCE%/*}"
mkdir -p "${DIR}/_bin"
cd "${DIR}/_bin"

# Download kube-apiserver if needed.
if [ ! -f "kube-apiserver-${KUBE_VERSION}" ]; then
    echo "Downloading kube-apiserver ${KUBE_VERSION}..."
    curl -L "${KUBERNETES_RELEASE_URL}/${KUBE_VERSION}/bin/linux/amd64/kube-apiserver" > kube-apiserver.tmp
    verify_checksum kube-apiserver.tmp "${KUBE_APISERVER_SHA256}"
    chmod +x kube-apiserver.tmp
    mv kube-apiserver.tmp "kube-apiserver-${KUBE_VERSION}"
fi
echo "Using kube-apiserver ${KUBE_VERSION}."
ln -sf "kube-apiserver-${KUBE_VERSION}" kube-apiserver

# Download kubectl if needed.
install_kubectl

# Download etcd if needed.
if [ ! -f "etcd-${ETCD_VERSION}" ]; then
    echo "Downloading etcd ${ETCD_VERSION}..."
    basename="etcd-${ETCD_VERSION}-linux-amd64"
    tarfile="${basename}.tar.gz"
    url="${ETCD_RELEASE_URL}/${ETCD_VERSION}/${tarfile}"
    curl -L "${url}" > "${tarfile}"
    verify_checksum "${tarfile}" "${ETCD_SHA256}"
    tar -zxf "${tarfile}"
    rm "${tarfile}"
    mv "${basename}/etcd" "etcd-${ETCD_VERSION}"
    rm -rf "${basename}"
fi
echo "Using etcd ${ETCD_VERSION}."
ln -sf "etcd-${ETCD_VERSION}" etcd
