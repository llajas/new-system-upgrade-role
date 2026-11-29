# Cloud Key LCD deployment

This helper accepts one framed binary on stdin. It has no path, service, or mode arguments. A trusted administrator installs it as root; Woodpecker connects as `cloudkey-deploy`, stages the artifact under local `/var/lib` (not the shared `/home` NFS mount), and may invoke only this no-argument helper through sudo. The deploy account home is also under `/var/lib` so its SSH configuration is not on that mount.

The helper expects `cloudkey-lcd-v1 <build-number> <size> <sha256>\n` followed by exactly that many binary bytes. It verifies size and digest, serializes updates, atomically replaces `/usr/local/bin/cloudkey-lcd`, keeps `/usr/local/bin/cloudkey-lcd.backup`, restarts only `cloudkey-lcd`, and restores the previous binary if systemd does not keep a stable active process. Build numbers must increase; retrying the same build with the same digest is a no-op.

SHA-256 here detects corruption/truncation, not malicious artifacts: anyone who can alter the protected deployment pipeline can choose code executed by the current root-run systemd unit. Restrict who can modify and run deployment code.

## Trusted one-time provisioning

Build the helper for the confirmed Cloud Key Debian/aarch64 target:

```sh
cd deploy/cloudkey-lcd-deploy
GOOS=linux GOARCH=arm64 CGO_ENABLED=0 go build -o /tmp/cloudkey-lcd-deploy .
cd ../..
```

From this repository root, an administrator provisions the deploy account, key, helper, sudoers rule, LCD unit, and absent-only `/etc/cloudkey.env` using the dedicated playbook. Supply the helper path, the public key line, the service unit path from `cloudkey-lcd`, and the normal administrator SSH key out-of-band:

```sh
ansible-playbook -i inventory provision-cloudkey-lcd.yml \
  --private-key "$ADMIN_SSH_KEY" \
  --extra-vars "lcd_helper_artifact=/tmp/cloudkey-lcd-deploy lcd_service_file=/path/to/cloudkey-lcd.service lcd_deploy_public_key='$DEPLOY_PUBLIC_KEY'"
```

The provisioning play refuses to proceed while the legacy `cloudkey` or `ck-ui` service is active. Confirm those services are obsolete and stop/disable them through an administrator before retrying. It does not touch the existing environment-file contents and does not start the LCD service.

## Deployment invocation

The isolated playbook applies only `cloudkey_lcd_deploy`; it never calls `site.yml`. Woodpecker publishes the binary to Gitea's Generic Package Registry under package `llajas/cloudkey-lcd`, with the release tag as package version. Ansible downloads that exact version on its controller using `GITEA_PACKAGE_TOKEN`, then stages it on the Cloud Key under local `/var/lib`. `lcd_build_number` is Woodpecker's monotonically increasing pipeline number. The deploy play explicitly disables inventory `ansible_become`; root is reached only through the fixed helper.

Gitea package versions are immutable: a repeated upload returns `409 Conflict`. The pipeline treats a retry as idempotent only when downloading that existing version produces the exact same binary. Link the owner-level `cloudkey-lcd` package to the repository once in Gitea so it appears on the repo Packages page.

The helper verifies systemd liveness only. The LCD has no application health endpoint, so visual and telemetry behavior still requires device QA after the first deployment.
