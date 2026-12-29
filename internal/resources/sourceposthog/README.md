# estuary_source_posthog

[Back to the provider documentation](../../../README.md)

This resource manages a [PostHog](https://docs.estuary.dev/reference/Connectors/capture-connectors/posthog) capture connector. Each binding captures one stream, such as events, persons or feature flags, from every project of a PostHog organization into an Estuary collection. The connector needs a personal API key whose scopes cover the streams to capture: discovery leaves out the others. See [Prerequisites](https://docs.estuary.dev/reference/Connectors/capture-connectors/posthog#prerequisites) for the scopes.

| Default image | Connector name |
|---|---|
| `ghcr.io/estuary/source-posthog:v1` | `source-posthog` |

## Table of Contents

- [Example Usage](#example-usage)
- [Importing](#importing)
- [Attributes](#attributes)
  - [`auto_discover`](#auto_discover)
  - [`backfill`](#backfill)
  - [`config`](#config)
  - [`config.credentials`](#configcredentials)
  - [`config.advanced`](#configadvanced)
  - [`bindings`](#bindings)
  - [`bindings.backfill`](#bindingsbackfill)
  - [`bindings.resource`](#bindingsresource)
- [Data Source](#data-source)

## Example Usage

A capture of two streams, with auto discovery adding every new one:

```hcl
variable "posthog_api_key" {
  type      = string
  sensitive = true
}

resource "estuary_source_posthog" "product" {
  name = "product"

  auto_discover = {
    add_new_bindings                = true
    evolve_incompatible_collections = true
  }

  config = {
    organization_id = "00000000-0000-0000-0000-000000000001"
    start_date      = "2024-01-01T00:00:00Z"

    credentials = {
      credentials_title = "Private App Credentials"
      access_token      = var.posthog_api_key
    }
  }

  bindings = [
    {
      resource = {
        name     = "Events"
        interval = "PT5M"
      }
    },
    {
      resource = {
        name     = "Persons"
        interval = "PT5M"
      }
      target = "acmeCo/product/posthog-persons"
    },
  ]
}
```

With `tenant = "acmeCo/"` set on the provider, this creates the capture `acmeCo/product/source-posthog`. The `Events` binding sets no `target`, so its data lands in the collection the connector discovery names, such as `acmeCo/product/Events`.

An organization on PostHog EU Cloud, with a stream backfilled every week:

```hcl
resource "estuary_source_posthog" "europe" {
  name = "product/europe"

  config = {
    organization_id = "00000000-0000-0000-0000-000000000002"

    credentials = {
      credentials_title = "Private App Credentials"
      access_token      = var.posthog_api_key
    }

    advanced = {
      base_url = "https://eu.posthog.com"
    }
  }

  bindings = [
    {
      resource = {
        name     = "PersonDistinctIds"
        interval = "PT5M"
        schedule = "0 0 * * 0"
      }
    },
  ]
}
```

> [!NOTE]
> `access_token` is a [write-only](https://developer.hashicorp.com/terraform/language/resources/ephemeral#write-only-arguments) attribute: Terraform never stores it in state or shows it in plans, and keeps only a salted hash of it to detect changes. See [Secrets](../../../docs/guides/secrets.md).

## Importing

```bash
terraform import estuary_source_posthog.product acmeCo/product/source-posthog
```

Set `name` with the tenant in the configuration, such as `acmeCo/product`, as the import stores it. Without the tenant, the first plan shows a change to `name`. Applying it only rewrites `name` in state and publishes nothing.

Secrets and bindings aren't imported, see [Existing Pipelines](../../../docs/guides/existing-pipelines.md). A configuration that matches the live endpoint and leaves `access_token` out plans no changes, and applies keep the API key Estuary holds. Once the configuration sets `access_token` or changes `config`, the apply publishes the endpoint with the configured key, so set it in that change, or the plan fails.

## Attributes

| Attribute | Type | Required | Description |
|---|---|---|---|
| `name` | String | Yes | Capture name (e.g., `product`). The provider `tenant` is added in front and `/source-posthog` at the end, unless they're already there. |
| `catalog_name` | String | Read-only | Catalog name the capture was created or imported under, with the tenant and connector name. Refreshes and deletions address it, so a provider `tenant` change replaces the capture. |
| `data_plane` | String | No | Data plane the capture runs in (e.g., `ops/dp/public/example-data-plane`), defaulting to the provider `data_plane` when the capture is created. Estuary can't move a live capture, so setting another data plane than it runs in fails the plan. See [Use Several Data Planes](../../../docs/guides/multiple-environments.md#use-several-data-planes). |
| `image` | String | No | Connector image. Defaults to `ghcr.io/estuary/source-posthog:v1`, and only its tag can change. See [Connector Versions](../../../docs/guides/task-settings.md#connector-versions). |
| `auto_discover` | Object | No | Periodically checks the PostHog organization for new streams and schema changes. See [`auto_discover`](#auto_discover). |
| `config` | Object | Yes | Authentication and capture settings of the PostHog organization. See [`config`](#config). |
| `bindings` | Set of Objects | Yes | Captured PostHog streams, one per binding. Their order doesn't matter, as Estuary identifies a binding by its resource path, so plans show only the bindings added, removed or changed. See [`bindings`](#bindings). |
| `shards` | Dynamic | No | Shard settings of the capture, with Estuary's own keys, e.g. `{ logLevel = "debug", disable = true }`. See [Shard Settings](../../../docs/guides/task-settings.md#shard-settings). |
| `keep_unmanaged_bindings` | Bool | No | Leaves the live bindings your configuration doesn't declare, such as those Estuary or the dashboard adds, untouched. `false` manages every binding, removing undeclared ones. Can't be `false` with `auto_discover`. Defaults to `true`. A provider control Estuary never sees. See [Bindings](../../../docs/guides/bindings.md). |
| `backfill` | Object | No | Backfill control of the whole capture. See [`backfill`](#backfill). |

### `auto_discover`

| Attribute | Type | Required | Description |
|---|---|---|---|
| `add_new_bindings` | Bool | No | Adds a binding for each stream found in the PostHog organization that isn't declared, when the capture is created and on each later discovery. Terraform doesn't manage those bindings; declare a binding to manage it. |
| `evolve_incompatible_collections` | Bool | No | Automatically updates the target collections when the source schema changes in a way they can't accept. |

### `backfill`

Backfill control of the whole capture, as the dashboard's **Backfill** button and **Backfill mode**. See [Backfill Control](../../../docs/guides/backfills.md#backfill-control).

| Attribute | Type | Required | Description |
|-----------|------|----------|-------------|
| `trigger` | Number | No | Set or raise it to backfill every enabled binding of the capture, including those Terraform doesn't manage. Disabled bindings are skipped. Setting it when the capture is created, or in the first apply after its import, backfills nothing. At least 1, and can't be lowered. See [Backfill Control](../../../docs/guides/backfills.md#backfill-control). |
| `strategy` | String | No | Default strategy of the bindings, which a binding's `backfill.strategy` overrides: `incremental` (default) captures again into the existing collection, `dataflowReset` resets the collection instead, backfilling its materializations and truncating their tables. Changing it alone publishes nothing. |

### `config`

| Attribute | Type | Required | Description |
|---|---|---|---|
| `credentials` | Object | Yes | How the connector authenticates with PostHog. See [`config.credentials`](#configcredentials). |
| `organization_id` | String | Yes | UUID of the PostHog organization, whose projects are all captured. PostHog shows it in the organization settings. |
| `start_date` | String | No | Captures only the data generated at or after this UTC time, as `YYYY-MM-DDTHH:MM:SSZ`. Defaults to 30 days before the present. |
| `advanced` | Object | No | Options for advanced users, rarely needed. See [`config.advanced`](#configadvanced). |

### `config.credentials`

| Attribute | Type | Required | Description |
|---|---|---|---|
| `credentials_title` | String | Yes | Authentication method, which must be `Private App Credentials`, the only one the connector has. |
| `access_token` | String | To create the capture | PostHog personal API key (e.g., `phx_...`). The connector requires it; an imported capture can leave it out to keep the key Estuary holds. Write-only, see the note above. |
| `access_token_hash` | String | Read-only | Salted hash of `access_token`, used to detect when it changes. |

### `config.advanced`

| Attribute | Type | Required | Description |
|---|---|---|---|
| `base_url` | String | No | URL of the PostHog instance: `https://app.posthog.com` (default) for US Cloud, `https://eu.posthog.com` for EU Cloud, or the URL of a self-hosted one. The plan rejects credentials in it, as state and logs would hold them in plain text. |

### `bindings`

| Attribute | Type | Required | Description |
|---|---|---|---|
| `resource` | Object | Yes | PostHog stream the binding captures. See [`bindings.resource`](#bindingsresource). |
| `target` | String | No | Estuary collection the data is captured into. A binding without it keeps its current collection. A new one gets the collection the connector discovery names, which `terraform plan` runs against the source (e.g., `acmeCo/product/Events`), see [Bindings](../../../docs/guides/bindings.md). |
| `disable` | Bool | No | Stops capturing the stream while keeping the binding in the capture. |
| `backfill` | Object | No | Backfill control of the binding. See [`bindings.backfill`](#bindingsbackfill). |
| `name` | String | Read-only | Collection of the binding, shown in every plan so you can tell which binding changes. |
| `resource_path` | List of String | Read-only | Resource path Estuary identifies the binding by, as in the dashboard. See [Bindings](../../../docs/guides/bindings.md). |

### `bindings.backfill`

Backfill control of the binding. See [Backfill Control](../../../docs/guides/backfills.md#backfill-control).

| Attribute | Type | Required | Description |
|-----------|------|----------|-------------|
| `trigger` | Number | No | Set or raise it to backfill the binding: capture the whole stream again from the start. Setting it on a binding Estuary doesn't have yet, when the capture is created, or in the first apply after an import, backfills nothing, while setting it on an existing binding Terraform takes over backfills it. At least 1, can't be lowered, and can't be set or raised on a disabled binding. See [Backfill Control](../../../docs/guides/backfills.md#backfill-control). |
| `strategy` | String | No | Overrides the capture's `backfill.strategy` for this binding: `incremental` captures again into the existing collection, `dataflowReset` resets the collection instead, backfilling its materializations and truncating their tables. Changing it alone publishes nothing. |

### `bindings.resource`

| Attribute | Type | Required | Description |
|---|---|---|---|
| `name` | String | Yes | Name of the captured stream, as the connector discovery and the dashboard list it. |
| `interval` | String | No | Time between two polls of the stream, as an ISO 8601 duration such as `PT5M`. Set it to the interval discovery gives the stream, as the dashboard shows: omitted, the connector polls again right away (`PT0S`). |
| `schedule` | String | No | Cron expression of the scheduled work the connector runs for the stream, in UTC with five fields (e.g., `55 23 * * *`). On PostHog, it backfills the stream again. `PersonDistinctIds` needs it to pick up every change, see [Notes on Specific Resources](https://docs.estuary.dev/reference/Connectors/capture-connectors/posthog#notes-on-specific-resources). Omitted, nothing is scheduled. |

## Data Source

`data "estuary_source_posthog"` reads every live binding of a capture by name: the declared ones, those discovery (`auto_discover`) adds and those added in the dashboard. Terraform doesn't manage live bindings, so the resource neither stores them nor shows them in plans: read them here, for a capture of this configuration or one managed elsewhere:

```hcl
# A capture of this configuration
data "estuary_source_posthog" "source" {
  name = estuary_source_posthog.source.name
}

# A capture managed elsewhere
data "estuary_source_posthog" "other" {
  name = "product"
}
```

| Attribute | Type | Required | Description |
|---|---|---|---|
| `name` | String | Yes | Capture name, as in the resource: the provider `tenant` is added in front and `/source-posthog` at the end, unless they're already there. |
| `live_bindings` | List of Objects | Read-only | Every live binding of the capture, with the attributes of [`bindings`](#bindings). |

> [!NOTE]
> See [Bindings](../../../docs/guides/bindings.md) for when the data source is read and how to use it.
