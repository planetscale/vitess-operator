#!/bin/bash

# This test upgrades MySQL from 8.0 to 8.4 the way an operator upgrade does for a cluster that runs
# the default images. The cluster starts on the images that the operator used to default to,
# vitess/lite:mysql80 with mysql:8.0.40, then the images are removed from its spec, so that it moves
# to the current defaults, vitess/lite:mysql84 with mysql:8.4.x. Both use the same Vitess build, so
# only MySQL changes.

source ./tools/test.env
source ./test/endtoend/utils.sh

# checkMysqldVersion:
# $1: number of vttablet pods expected
# $2: regular expression that the version of the mysqld of every vttablet pod must match
function checkMysqldVersion() {
  local nb_tablets="$1"
  local version_regex="$2"

  local vttablet version found=0
  for vttablet in $(kubectl get pods -n example --no-headers -o custom-columns=":metadata.name" | grep "vttablet"); do
    version="$(kubectl exec -n example "${vttablet}" -c mysqld -- mysql -S "/vt/socket/mysql.sock" -u root -sN -e "select @@version")"
    if ! [[ "${version}" =~ ${version_regex} ]]; then
      echo "ERROR: the mysqld of ${vttablet} runs ${version}, expected ${version_regex}"
      printMysqlErrorFiles
      exit 1
    fi
    echo "The mysqld of ${vttablet} runs ${version}"
    found=$((found + 1))
  done

  if [[ "${found}" -ne "${nb_tablets}" ]]; then
    echo "ERROR: checked the mysqld of ${found} vttablet pods, expected ${nb_tablets}"
    exit 1
  fi
}

# checkInPlaceUpgrade:
# $1: MySQL version the data was upgraded from, as MySQL logs it (80040 for 8.0.40)
# $2: major and minor version the data was upgraded to, as MySQL logs it (804 for 8.4)
#
# Checks that the mysqld of every vttablet pod upgraded the data that the previous version left in
# its data volume, rather than starting from an empty one.
function checkInPlaceUpgrade() {
  local from="$1"
  local to="$2"

  local vttablet
  for vttablet in $(kubectl get pods -n example --no-headers -o custom-columns=":metadata.name" | grep "vttablet"); do
    if ! kubectl logs -n example "${vttablet}" -c mysqld | grep -qE "Server upgrade from '${from}' to '${to}[0-9]{2}' completed"; then
      echo "ERROR: the mysqld of ${vttablet} did not upgrade its data from ${from} to ${to}xx"
      printMysqlErrorFiles
      exit 1
    fi
    echo "The mysqld of ${vttablet} upgraded its data from ${from}"
  done
}

# checkSafeUpgradeEvents:
# $1: number of vttablet pods expected
#
# Before it restarts a tablet on a new MySQL minor or major version, the operator sets
# innodb_fast_shutdown to 0, so that mysqld shuts down cleanly for the upgrade, and records a
# MySQL_Upgrade event on the pod. Checks that it did so for every tablet.
function checkSafeUpgradeEvents() {
  local nb_tablets="$1"

  local pods
  pods="$(kubectl get events -n example --field-selector reason=MySQL_Upgrade -o jsonpath='{range .items[*]}{.involvedObject.name}{"\n"}{end}' | grep "vttablet" | sort -u | wc -l | tr -d ' ')"
  if [[ "${pods}" -ne "${nb_tablets}" ]]; then
    echo "ERROR: the operator prepared ${pods} vttablet pods for the MySQL upgrade, expected ${nb_tablets}"
    kubectl get events -n example --field-selector reason=MySQL_Upgrade
    exit 1
  fi
  echo "The operator prepared ${pods} vttablet pods for the MySQL upgrade"
}

# checkBackup takes a backup of commerce/-, which runs Percona XtraBackup from the vttablet image
# against the mysqld of the mysqld image, so the two must be built for the same MySQL version.
function checkBackup() {
  echo "Taking a backup of commerce/-"
  if ! vtctldclient BackupShard commerce/-; then
    echo "ERROR: BackupShard failed"
    printMysqlErrorFiles
    exit 1
  fi

  if [[ "$(vtctldclient GetBackups commerce/- | wc -l | tr -d ' ')" -lt 1 ]]; then
    echo "ERROR: no backup of commerce/- found"
    exit 1
  fi
  echo "Backup of commerce/- taken"
}

# Test setup
setupKindCluster
cd test/endtoend/operator || exit 1

get_started "operator-latest.yaml" "101_initial_cluster_mysql80.yaml"
checkSemiSyncSetup
checkMysqldVersion 3 '^8\.0\.40$'
checkPodSpecBySelectorWithTimeout example "planetscale.com/component=vtgate" 1 '"--mysql-server-version=8\.0\.40-Vitess"'

echo "Move the cluster to the default images"
kubectl apply -f cluster_mysql_defaults.yaml

# Each vttablet pod runs the vttablet image in its vttablet container and two init containers, and
# the mysqld image in its mysqld container.
checkPodSpecBySelectorWithTimeout example "planetscale.com/component=vttablet" 9 '"image":"vitess/lite:mysql84"'
checkPodSpecBySelectorWithTimeout example "planetscale.com/component=vttablet" 3 '"image":"mysql:8\.4\.[0-9]+"'
waitForOperatorToObserveSpec example
waitForScheduledRolloutsToFinish example "planetscale.com/cluster=example"
checkPodStatusWithTimeout "example-vttablet-zone1(.*)3/3(.*)Running(.*)" 3
checkPodSpecBySelectorWithTimeout example "planetscale.com/component=vtgate" 1 '"image":"vitess/lite:mysql84"'
checkPodSpecBySelectorWithTimeout example "planetscale.com/component=vtgate" 1 '"--mysql-server-version=8\.4\.[0-9]+-Vitess"'

checkSafeUpgradeEvents 3
checkMysqldVersion 3 '^8\.4\.[0-9]+$'
checkInPlaceUpgrade 80040 804

setupPortForwarding
waitForKeyspaceToBeServing commerce - 2
verifyDataCommerce
checkSemiSyncSetup
checkBackup

# Teardown
teardownKindCluster
