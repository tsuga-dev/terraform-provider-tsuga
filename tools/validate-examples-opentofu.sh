#!/bin/bash
# Validates every example with OpenTofu against the provider binary built in the repository root.
set -euo pipefail

repository_root="$(cd "$(dirname "$0")/.." && pwd)"
work_dir="$(mktemp -d)"
trap 'rm -rf "$work_dir"' EXIT

cat >"$work_dir/tofu.rc" <<EOF
provider_installation {
  dev_overrides {
    "tsuga-dev/tsuga" = "$repository_root"
  }
  direct {}
}
EOF
export TF_CLI_CONFIG_FILE="$work_dir/tofu.rc"

for example in "$repository_root"/examples/resources/*/resource.tf "$repository_root"/examples/data-sources/*/data-source.tf; do
	example_dir="$work_dir/${example#"$repository_root"/examples/}"
	mkdir -p "$example_dir"
	cp "$example" "$example_dir/"
	cat >"$example_dir/terraform.tf" <<EOF
terraform {
  required_providers {
    tsuga = {
      source = "tsuga-dev/tsuga"
    }
  }
}
EOF
	# Some examples read a certificate that users provide themselves.
	touch "$example_dir/okta.pem"

	echo "Validating ${example#"$repository_root"/}"
	cd "$example_dir"
	# dev_overrides makes init unnecessary, except for examples that also use another provider.
	tofu validate >/dev/null 2>&1 || { tofu init -backend=false -input=false >/dev/null && tofu validate; }
done
