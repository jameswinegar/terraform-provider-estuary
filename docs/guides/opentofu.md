---
page_title: "OpenTofu"
description: |-
  Use the provider with OpenTofu.
---

# OpenTofu

The provider runs on [OpenTofu](https://opentofu.org) 1.11 or later. Earlier versions don't support the [write-only attributes](https://opentofu.org/docs/language/ephemerality/write-only-attributes/) that keep connector secrets out of state.

## Installation

The provider isn't in the OpenTofu Registry yet, so OpenTofu doesn't find `estuary/estuary`. Set `source` to the full Terraform Registry address:

```hcl
terraform {
  required_version = ">= 1.11"

  required_providers {
    estuary = {
      source  = "registry.terraform.io/estuary/estuary"
      version = "~> 0.1.3"
    }
  }
}
```

Then run `tofu init`. The provider runs [`flowctl`](https://docs.estuary.dev/concepts/flowctl/) to reach Estuary, so it must be installed where OpenTofu runs.

Every module that uses the provider needs the same `source`, as OpenTofu reads `estuary/estuary` as another provider.

The rest of these docs applies as written, with `tofu` in place of `terraform` in commands. Warnings and errors name Terraform.

## Moving From Terraform

The full address is the one Terraform records in state for `estuary/estuary`, so OpenTofu keeps managing the same captures and materializations:

1. Back up the state.
2. Set `source` to the full address in every module that uses the provider.
3. Run `tofu init`, then `tofu plan`. The plan shows no changes for a configuration Terraform already applied.
