---
page_title: "Pulumi"
description: |-
  Use the provider from Pulumi programs, such as in TypeScript or Python.
---

# Pulumi

Pulumi runs this provider through its [Terraform provider bridge](https://www.pulumi.com/docs/iac/concepts/providers/any-terraform-provider/), which generates an SDK in the language of your project. Every resource and data source is available.

## Installation

In a Pulumi project, add the provider with its full Terraform Registry address:

```bash
pulumi package add terraform-provider registry.terraform.io/estuary/estuary
```

To pin a version, add it at the end, such as `0.1.3`. The provider runs [`flowctl`](https://docs.estuary.dev/concepts/flowctl/) to reach Estuary, so it must be installed where Pulumi runs.

## Authentication

Set the refresh token in `FLOW_AUTH_TOKEN`, and the tenant and connector secrets in the stack configuration:

```bash
export FLOW_AUTH_TOKEN="<refresh token>"

pulumi config set estuary:tenant acmeCo/
pulumi config set --secret postgresPassword
```

## Your First Materialization

Two collections materialized to PostgreSQL. Attributes have the names of the resource pages, in camel case in TypeScript, such as `authType` for `auth_type`.

### TypeScript

```typescript
import * as pulumi from "@pulumi/pulumi";
import * as estuary from "@pulumi/estuary";

const config = new pulumi.Config();

const analytics = new estuary.MaterializationPostgres("analytics", {
    name: "analytics",
    config: {
        address: "123.4.567.89:5432",
        user: "flow_materialize",
        database: "analytics",
        credentials: {
            authType: "UserPassword",
            password: config.requireSecret("postgresPassword"),
        },
    },
    bindings: [
        { source: "acmeCo/mongodb/shop/users", resource: { table: "users" } },
        { source: "acmeCo/mongodb/shop/orders", resource: { table: "orders" } },
    ],
}, { deleteBeforeReplace: true });

export const catalogName = analytics.catalogName;
```

### Python

```python
import pulumi
import pulumi_estuary as estuary

config = pulumi.Config()

analytics = estuary.MaterializationPostgres(
    "analytics",
    name="analytics",
    config={
        "address": "123.4.567.89:5432",
        "user": "flow_materialize",
        "database": "analytics",
        "credentials": {
            "auth_type": "UserPassword",
            "password": config.require_secret("postgresPassword"),
        },
    },
    bindings=[
        {"source": "acmeCo/mongodb/shop/users", "resource": {"table": "users"}},
        {"source": "acmeCo/mongodb/shop/orders", "resource": {"table": "orders"}},
    ],
    opts=pulumi.ResourceOptions(delete_before_replace=True),
)

pulumi.export("catalog_name", analytics.catalog_name)
```

```bash
pulumi preview --refresh --diff
pulumi up --refresh
```

This creates the materialization `acmeCo/analytics/materialize-postgres` (`tenant` + `name` + the connector name).

## Differences From Terraform

- **Secrets:** Pulumi state keeps the connector secrets, encrypted by the secrets provider of the stack, while Terraform state keeps only a hash. A changed secret shows in previews in both. See [Secrets](https://registry.terraform.io/providers/estuary/estuary/latest/docs/guides/secrets).
- **Replacements:** a change of the catalog name replaces the resource. Pulumi creates the new one before it deletes the old one, so both run for a moment. Set `deleteBeforeReplace`, `delete_before_replace` in Python, to delete the old one first, as Terraform does.
- **Changes made outside Pulumi:** `pulumi preview` and `pulumi up` compare with the stored state, so they miss changes such as dashboard edits. Add `--refresh` to read Estuary first, as `terraform plan` does.
- **Messages:** warnings and errors name Terraform and its commands. Read `terraform plan` as `pulumi preview --refresh`, and `terraform apply` as `pulumi up --refresh`.

## Looking Up a Binding

The `bindings` output isn't in the order you declare, and an update can change its order. To use the collection of a binding, find it by its resource rather than by its position:

```typescript
const users = shop.bindings.apply(bindings => bindings.find(binding => binding.resource.stream === "users")!.target);
```

```python
users = shop.bindings.apply(
    lambda bindings: next(binding.target for binding in bindings if binding.resource.stream == "users")
)
```

Here, `shop` is a `SourcePostgres` capture. Other connectors have their own `resource` attributes.

## Using Several Providers

A data source function, such as `getSourcePostgres`, runs on the default provider, which reads the stack configuration. When you create a provider in your program, such as for another tenant, pass it to the function too, or the function looks up the name without that tenant:

```typescript
const live = estuary.getSourcePostgres({ name: "postgres" }, { provider });
```

## Importing

To manage an existing capture or materialization, declare it with its catalog name in the `import` resource option, `import_` in Python:

```typescript
{ import: "acmeCo/analytics/materialize-postgres" }
```

Run `pulumi up`, then remove the option. [Existing Pipelines](https://registry.terraform.io/providers/estuary/estuary/latest/docs/guides/existing-pipelines) lists what an import leaves out, such as bindings and secrets.
