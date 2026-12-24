#!/bin/bash

# This test upgrades the operator for a cluster that runs the default images, from the last release
# of the operator (operator.yaml), whose defaults run Vitess on MySQL 8.0, to this one, whose defaults
# run the next Vitess release on MySQL 8.4. As for users, the operator upgrade alone moves the cluster
# to the new images, upgrading Vitess and MySQL in the same rollout.
#
# Once operator.yaml is a release whose defaults run MySQL 8.4, the first checks of the MySQL version
# fail: the upgrade from MySQL 8.0 is then no longer the one operator users make, so retire this test.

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
# $1: major and minor version the data was upgraded from, as MySQL logs it (800 for 8.0)
# $2: major and minor version the data was upgraded to, as MySQL logs it (804 for 8.4)
#
# Checks that the mysqld of every vttablet pod upgraded the data that the previous version left in
# its data volume, rather than starting from an empty one. MySQL logs, for instance,
# "Server upgrade from '80040' to '80413' completed."
function checkInPlaceUpgrade() {
  local from="$1"
  local to="$2"

  local vttablet
  for vttablet in $(kubectl get pods -n example --no-headers -o custom-columns=":metadata.name" | grep "vttablet"); do
    if ! kubectl logs -n example "${vttablet}" -c mysqld | grep -qE "Server upgrade from '${from}[0-9]{2}' to '${to}[0-9]{2}' completed"; then
      echo "ERROR: the mysqld of ${vttablet} did not upgrade its data from ${from}xx to ${to}xx"
      printMysqlErrorFiles
      exit 1
    fi
    echo "The mysqld of ${vttablet} upgraded its data from ${from}xx"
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

# checkBackup takes a backup of commerce/- with the builtin engine, the default one, which stops and
# restarts the mysqld of a replica on the upgraded data.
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

get_started "operator.yaml" "cluster_mysql_defaults.yaml"
checkSemiSyncSetup
checkMysqldVersion 3 '^8\.0\.[0-9]+$'
checkPodSpecBySelectorWithTimeout example "planetscale.com/component=vtgate" 1 '"--mysql[-_]server[-_]version=8\.0\.[0-9]+-Vitess"'

echo "Upgrade Vitess Operator"
kubectl apply -f operator-latest.yaml
checkPodSpecBySelectorWithTimeout default "app=vitess-operator" 1 '"image":"vitess-operator-pr:latest"'
checkPodStatusWithTimeout "vitess-operator(.*)1/1(.*)Running(.*)"

# The new defaults reach the tablets through a rollout that the operator starts on its own, so wait
# for its end state first: each vttablet pod runs the vttablet image in its vttablet container and
# two init containers, and the mysqld image in its mysqld container.
checkPodSpecBySelectorWithTimeout example "planetscale.com/component=vttablet" 9 '"image":"vitess/lite:mysql84"'
checkPodSpecBySelectorWithTimeout example "planetscale.com/component=vttablet" 3 '"image":"mysql:8\.4\.[0-9]+"'
waitForOperatorToObserveSpec example
waitForScheduledRolloutsToFinish example "planetscale.com/cluster=example"
checkPodStatusWithTimeout "example-vttablet-zone1(.*)3/3(.*)Running(.*)" 3
checkPodSpecBySelectorWithTimeout example "planetscale.com/component=vtgate" 1 '"image":"vitess/lite:mysql84"'
checkPodSpecBySelectorWithTimeout example "planetscale.com/component=vtgate" 1 '"--mysql-server-version=8\.4\.[0-9]+-Vitess"'
verifyVtGateVersion "25.0.0"

checkSafeUpgradeEvents 3
checkMysqldVersion 3 '^8\.4\.[0-9]+$'
checkInPlaceUpgrade 800 804

setupPortForwarding
waitForKeyspaceToBeServing commerce - 2
verifyDataCommerce
checkSemiSyncSetup
checkBackup

# Teardown
teardownKindCluster
