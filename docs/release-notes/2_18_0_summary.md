## Major Changes

### Table of Contents

- **[Upgrade Path](#upgrade-path)**
  - **[MySQL](#mysql-upgrade-path)**

### <a id="upgrade-path"/>Upgrade Path</a>

#### <a id="mysql-upgrade-path"/>MySQL</a>

MySQL 8.0 has reached its end of life, and Vitess builds its default `vitess/lite` image with MySQL 8.4 since `v23.0.0`.
The default images of the operator now use MySQL 8.4 too:

- the default mysqld image changed from `mysql:8.0.40` to `mysql:8.4.13`;
- the default Vitess image changed from `vitess/lite:latest` to `vitess/lite:mysql84`, so that the tools it provides,
  such as Percona XtraBackup and MySQL Shell, match the default mysqld image.

This only affects clusters that do not set `spec.images` for mysqld and the Vitess components.
For those clusters, upgrading the operator upgrades MySQL from 8.0 to 8.4, in the same rollout as the upgrade of
Vitess to its new default version. This upgrade cannot be undone: MySQL 8.0 cannot start on data that MySQL 8.4 has
upgraded. To upgrade Vitess and MySQL one at a time instead, set the images to stay on MySQL 8.0 as shown below
before you upgrade the operator, then remove them once Vitess runs the new version.

To upgrade to MySQL 8.4, follow this path:

1. Add `innodb_fast_shutdown=0` to your extra cnf in your YAML file.
2. Apply this file.
3. Wait for all the pods to be healthy.
4. Upgrade the operator.
5. Wait for all the pods to be healthy.
6. Remove `innodb_fast_shutdown=0` from your extra cnf in your YAML file.
7. Apply this file.

To stay on MySQL 8.0 for now, set the images in your YAML file before you upgrade the operator, for instance:

```yaml
spec:
  images:
    vtctld: vitess/lite:v25.0.0-mysql80
    vtgate: vitess/lite:v25.0.0-mysql80
    vttablet: vitess/lite:v25.0.0-mysql80
    vtorc: vitess/lite:v25.0.0-mysql80
    vtbackup: vitess/lite:v25.0.0-mysql80
    mysqld:
      mysql80Compatible: mysql:8.0.40
```
