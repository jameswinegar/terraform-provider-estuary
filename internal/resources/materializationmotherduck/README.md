# estuary_materialization_motherduck

[Back to the provider documentation](../../../README.md)

This resource manages a [MotherDuck](https://docs.estuary.dev/reference/Connectors/materialization-connectors/motherduck/) materialization connector. Each binding materializes one Estuary collection into a MotherDuck table, which the connector creates. The connector stages the data in a bucket you own, in Amazon S3, an S3-compatible service such as Cloudflare R2, Google Cloud Storage or Azure Blob Storage. Estuary recommends an S3 bucket in `us-east-1` for performance and cost. See [Prerequisites](https://docs.estuary.dev/reference/Connectors/materialization-connectors/motherduck/#prerequisites) for the permissions each kind of bucket needs.

| Default image | Connector name |
|---|---|
| `ghcr.io/estuary/materialize-motherduck:v4` | `materialize-motherduck` |

## Table of Contents

- [Example Usage](#example-usage)
- [Importing](#importing)
- [Attributes](#attributes)
  - [`source`](#source)
  - [`target_naming`](#target_naming)
  - [`config`](#config)
  - [`config.staging_bucket`](#configstaging_bucket)
  - [`config.sync_schedule`](#configsync_schedule)
  - [`config.advanced`](#configadvanced)
  - [`backfill`](#backfill)
  - [`bindings`](#bindings)
  - [`bindings.backfill`](#bindingsbackfill)
  - [`bindings.resource`](#bindingsresource)
  - [`bindings.fields`](#bindingsfields)

## Example Usage

A materialization staging data in Google Cloud Storage. It follows a PostgreSQL capture, whose new collections are materialized as they're added, and declares two tables, one of them fed by another capture:

```hcl
variable "motherduck_token" {
  type      = string
  sensitive = true
}

variable "staging_credentials_json" {
  type      = string
  sensitive = true
}

variable "staging_hmac_secret" {
  type      = string
  sensitive = true
}

resource "estuary_materialization_motherduck" "analytics" {
  name = "analytics"

  source = {
    capture            = "acmeCo/shop/source-postgres"
    fields_recommended = "1"
  }

  target_naming = {
    strategy = "matchSourceStructure"
  }

  config = {
    token    = var.motherduck_token
    database = "analytics"
    schema   = "main"

    staging_bucket = {
      staging_bucket_type = "GCS"
      bucket_gcs          = "acmeco-staging"
      credentials_json    = var.staging_credentials_json
      gcs_hmac_access_id  = "GOOG1EXAMPLE"
      gcs_hmac_secret     = var.staging_hmac_secret
    }

    sync_schedule = {
      sync_frequency = "15m"
    }
  }

  bindings = [
    {
      source   = "acmeCo/shop/public/orders"
      resource = { schema = "public", table = "orders" }
      fields   = { recommended = "1" }
    },
    {
      source   = "acmeCo/product/Events"
      resource = { schema = "product", table = "events", delta_updates = true }
    },
  ]
}
```

With `tenant = "acmeCo/"` set on the provider, this creates the materialization `acmeCo/analytics/materialize-motherduck`.

A materialization staging data in Amazon S3, with hard deletes:

```hcl
variable "aws_secret_access_key" {
  type      = string
  sensitive = true
}

resource "estuary_materialization_motherduck" "raw" {
  name = "raw"

  config = {
    token       = var.motherduck_token
    database    = "raw"
    schema      = "main"
    hard_delete = true

    staging_bucket = {
      staging_bucket_type   = "S3"
      bucket_s3             = "acmeco-staging"
      region                = "us-east-1"
      aws_access_key_id     = "AKIAIOSFODNN7EXAMPLE"
      aws_secret_access_key = var.aws_secret_access_key
    }
  }

  bindings = [
    {
      source   = "acmeCo/shop/public/customers"
      resource = { table = "customers" }
    },
  ]
}
```

> [!NOTE]
> `token`, `aws_secret_access_key`, `credentials_json`, `gcs_hmac_secret` and `storage_account_key` are [write-only](https://developer.hashicorp.com/terraform/language/resources/ephemeral#write-only-arguments) attributes: Terraform never stores them in state or shows them in plans, and keeps only a salted hash of each to detect changes. See [Secrets](../../../docs/guides/secrets.md).

## Importing

```bash
terraform import estuary_materialization_motherduck.analytics acmeCo/analytics/materialize-motherduck
```

Set `name` with the tenant in the configuration, such as `acmeCo/analytics`, as the import stores it. Without the tenant, the first plan shows a change to `name`. Applying it only rewrites `name` in state and publishes nothing.

Secrets and bindings aren't imported, see [Existing Pipelines](../../../docs/guides/existing-pipelines.md). A configuration that matches the live endpoint and leaves the secrets out plans no changes, and applies keep the ones Estuary holds. Once the configuration sets a secret or changes `config`, the apply publishes the endpoint with the secrets the configuration sets and no others, so set all of them in that change, or the plan fails.

## Attributes

| Attribute | Type | Required | Description |
|---|---|---|---|
| `name` | String | Yes | Materialization name (e.g., `warehouse`). The provider `tenant` is added in front and `/materialize-motherduck` at the end, unless they're already there. |
| `catalog_name` | String | Read-only | Catalog name the materialization was created or imported under, with the tenant and connector name. Refreshes and deletions address it, so a provider `tenant` change replaces the materialization. |
| `data_plane` | String | No | Data plane the materialization runs in (e.g., `ops/dp/public/example-data-plane`), defaulting to the provider `data_plane` when the materialization is created. Estuary can't move a live materialization, so setting another data plane than it runs in fails the plan. See [Use Several Data Planes](../../../docs/guides/multiple-environments.md#use-several-data-planes). |
| `image` | String | No | Connector image. Defaults to `ghcr.io/estuary/materialize-motherduck:v4`, and only its tag can change. See [Connector Versions](../../../docs/guides/task-settings.md#connector-versions). |
| `source` | Object | No | Settings of the bindings Estuary adds, optionally following a capture. See [`source`](#source). |
| `target_naming` | Object | No | How Estuary names the tables of the bindings it adds. A change only names the bindings added from then on: existing ones keep their schema and table. See [`target_naming`](#target_naming). |
| `on_incompatible_schema_change` | String | No | What an automated change, such as a capture discovery, does when it's incompatible with a materialized table: `backfill` (default) backfills the affected bindings, `disableBinding` disables them, `disableTask` disables the materialization, and `abort` stops the automated change. Bindings can override it. See [Schema Evolution](https://docs.estuary.dev/concepts/advanced/evolutions/#what-do-schema-evolutions-do). |
| `config` | Object | Yes | Token, database, staging bucket and schedule of the materialization. See [`config`](#config). |
| `bindings` | Set of Objects | Yes | Materialized collections, one per binding. Their order doesn't matter, as Estuary identifies a binding by its resource path, so plans show only the bindings added, removed or changed. See [`bindings`](#bindings). |
| `backfill` | Object | No | Backfill control of the whole materialization. See [`backfill`](#backfill). |
| `shards` | Dynamic | No | Shard settings of the materialization, with Estuary's own keys, e.g. `{ logLevel = "debug", disable = true }`. See [Shard Settings](../../../docs/guides/task-settings.md#shard-settings). |
| `keep_unmanaged_bindings` | Bool | No | Leaves the live bindings your configuration doesn't declare, such as those Estuary or the dashboard adds, untouched. `false` manages every binding, removing undeclared ones. Can't be `false` with `source.capture`. Defaults to `true`. A provider control Estuary never sees. See [Bindings](../../../docs/guides/bindings.md). |

### `source`

| Attribute | Type | Required | Description |
|---|---|---|---|
| `capture` | String | No | Full name of a capture whose bindings the materialization follows (e.g., `acmeCo/aurora/source-amazon-aurora-postgres`). The provider `tenant` isn't added to it. Each collection added to the capture gets a binding here, and bindings removed from the capture are kept. |
| `delta_updates` | Bool | No | Whether added bindings use delta updates. Defaults to `false`. |
| `fields_recommended` | String | No | `fields.recommended` of added bindings: `"0"`, `"1"`, `"2"`, … or `"unlimited"`, see [`bindings.fields`](#bindingsfields). Defaults to `"unlimited"`. |

> [!TIP]
> Bindings Estuary adds through `capture` get only these settings and [`target_naming`](#target_naming). Declare a binding to give it its own settings, see [Bindings](../../../docs/guides/bindings.md).

### `target_naming`

| Attribute | Type | Required | Description |
|---|---|---|---|
| `strategy` | String | Yes | How added bindings name their schema and table from their collection (e.g., `acmeCo/aurora/public/orders`): `matchSourceStructure` keeps the source schema and table (`public.orders`), `singleSchema` puts every table in `schema` (`<schema>.orders`), and `prefixTableNames` puts every table in `schema` with the source schema as table prefix (`<schema>.public_orders`). |
| `schema` | String | No | Schema of every table, with `singleSchema` and `prefixTableNames`. |
| `skip_common_defaults` | Bool | No | With `prefixTableNames`, doesn't prefix the common default schemas `public` and `dbo` (`orders` instead of `public_orders`). Defaults to `false`. |
| `schema_template` | String | No | With `matchSourceStructure`, template of the schema name around `{{schema}}` (e.g., `raw_{{schema}}`). |
| `table_template` | String | No | Template of the table name around `{{table}}` (e.g., `{{table}}_v2`). |

> [!TIP]
> Changing `target_naming` only affects the bindings added afterwards, never the existing ones. See [Target Resource Naming Conventions](https://docs.estuary.dev/concepts/materialization/#target-resource-naming-conventions).

### `config`

| Attribute | Type | Required | Description |
|---|---|---|---|
| `token` | String | To create the materialization | MotherDuck service token. The connector requires it; an imported materialization can leave it out to keep the token Estuary holds. Write-only, see the note above. |
| `token_hash` | String | Read-only | Salted hash of `token`, used to detect when it changes. |
| `database` | String | Yes | MotherDuck database of every table. |
| `schema` | String | Yes | Schema of the bound tables, unless a binding sets its own, and of the materialization metadata table (e.g., `main`). Changing it makes the connector process every collection again, see [Multiple Materializations](https://docs.estuary.dev/reference/Connectors/materialization-connectors/motherduck/#running-multiple-materializations-to-the-same-database). |
| `hard_delete` | Bool | No | Deletes rows when the source deletes them. By default, the `_meta/op` column marks deleted rows. |
| `staging_bucket` | Object | Yes | Bucket data is staged in before MotherDuck loads it. See [`config.staging_bucket`](#configstaging_bucket). |
| `sync_schedule` | Object | No | When and how often transactions run. See [`config.sync_schedule`](#configsync_schedule). |
| `advanced` | Object | No | Options for advanced users, rarely needed. See [`config.advanced`](#configadvanced). |

### `config.staging_bucket`

The connector rejects a staging bucket without the attributes its type requires when the materialization is published.

| Attribute | Type | Required | Description |
|---|---|---|---|
| `staging_bucket_type` | String | Yes | Object storage of the staging bucket: `S3` (Amazon S3 or an S3-compatible service such as Cloudflare R2), `GCS` (Google Cloud Storage) or `Azure` (Azure Blob Storage). |
| `bucket_s3` | String | With `S3` | Name of the S3 bucket, without dots. |
| `aws_access_key_id` | String | With `S3` | Access key ID of a user that can read and write the bucket. |
| `aws_secret_access_key` | String | With `S3` | Secret access key of that user. Write-only, see the note above. |
| `aws_secret_access_key_hash` | String | Read-only | Salted hash of `aws_secret_access_key`, used to detect when it changes. |
| `region` | String | With `S3` | Region of the S3 bucket (e.g., `us-east-1`, or `auto` on Cloudflare R2). |
| `bucket_path_s3` | String | No | Prefix of the objects staged in the S3 bucket. |
| `endpoint` | String | No | URL of an S3-compatible service (e.g., `https://<account-id>.r2.cloudflarestorage.com` for Cloudflare R2). Omitted, the bucket is in Amazon S3. The plan rejects credentials in it, as state and logs would hold them in plain text. |
| `bucket_gcs` | String | With `GCS` | Name of the Cloud Storage bucket. |
| `credentials_json` | String | With `GCS` | Key of a service account that can read and write the bucket, as a JSON string. Write-only, see the note above. |
| `credentials_json_hash` | String | Read-only | Salted hash of `credentials_json`, used to detect when it changes. |
| `gcs_hmac_access_id` | String | With `GCS` | Access ID of an HMAC key of that service account. |
| `gcs_hmac_secret` | String | With `GCS` | Secret of that HMAC key. Write-only, see the note above. |
| `gcs_hmac_secret_hash` | String | Read-only | Salted hash of `gcs_hmac_secret`, used to detect when it changes. |
| `bucket_path_gcs` | String | No | Prefix of the objects staged in the Cloud Storage bucket. |
| `storage_account_name` | String | With `Azure` | Name of the storage account. |
| `storage_account_key` | String | With `Azure` | Access key of the storage account. Write-only, see the note above. |
| `storage_account_key_hash` | String | Read-only | Salted hash of `storage_account_key`, used to detect when it changes. |
| `container_name` | String | With `Azure` | Name of the blob container. |
| `bucket_path_azure` | String | No | Prefix of the objects staged in the container. |

An imported materialization can leave out the secrets of its bucket, like `token`, while its endpoint doesn't change.

### `config.sync_schedule`

| Attribute | Type | Required | Description |
|---|---|---|---|
| `sync_frequency` | String | No | How often transactions run once the materialization is caught up: `0s`, `30s`, `1m`, `2m30s`, `5m`, `15m`, `20m`, `30m`, `1h`, `2h` or `4h`. It applies all day, every day, unless the fast sync window and days limit it. Defaults to `30m`. |
| `timezone` | String | No | Timezone of the fast sync window and days, as an IANA name (e.g., `America/New_York`) or a `+HH:MM` offset. |
| `fast_sync_start_time` | String | No | Time of day, as `HH:MM` (e.g., `09:00`), when transactions start running at `sync_frequency`. Before it they run every 4 hours. |
| `fast_sync_stop_time` | String | No | Time of day, as `HH:MM` (e.g., `17:00`), when transactions stop running at `sync_frequency`. After it they run every 4 hours. |
| `fast_sync_enabled_days` | String | No | Days when `sync_frequency` applies, such as `M-F`, `M,W,F` or `Su-T,Th-S`. On other days transactions run every 4 hours. Defaults to every day. |

> [!TIP]
> The schedule applies once the materialization catches up. Backfills run as fast as possible. Set `sync_frequency` to `0s` for the lowest latency. See [Materialization Sync Schedule](https://docs.estuary.dev/reference/materialization-sync-schedule/).

### `config.advanced`

| Attribute | Type | Required | Description |
|---|---|---|---|
| `no_flow_document` | Bool | No | Stops requiring the `flow_document` field in bindings with standard updates. Defaults to `false`, see [Field Selection](../../../docs/guides/bindings.md#field-selection). |
| `feature_flags` | String | No | Connector settings for edge cases and experimental features, see [Feature Flags](https://docs.estuary.dev/guides/advanced-usage/feature-flags/). Intended for Estuary internal use: change them only as directed by Estuary support. |

### `backfill`

Backfill control of the whole materialization, as the dashboard's **Backfill** button under **Source Collections → Advanced options**. See [Backfill Control](../../../docs/guides/backfills.md#backfill-control).

| Attribute | Type | Required | Description |
|---|---|---|---|
| `trigger` | Number | No | Set or raise it to backfill every enabled binding of the materialization, those Estuary adds through `source.capture` included: each table is truncated and materialized again from its collection. Disabled bindings are skipped. Setting it when the materialization is created, or in the first apply after its import, backfills nothing. At least 1, and can't be lowered. See [Backfill Control](../../../docs/guides/backfills.md#backfill-control). |

### `bindings`

| Attribute | Type | Required | Description |
|---|---|---|---|
| `source` | String | Yes | Estuary collection the binding materializes (e.g., `acmeCo/mongodb/shop/orders`). The provider `tenant` isn't added to it. Changing it keeps the binding, which Estuary identifies by its resource path, see [Bindings](../../../docs/guides/bindings.md). |
| `not_before` | String | No | Materializes only the documents published at or after this RFC 3339 time (e.g., `2026-01-01T00:00:00Z`). It's only a filter: changing it doesn't reprocess the documents already read. See [Time Travel](https://docs.estuary.dev/reference/time-travel/). |
| `not_after` | String | No | Materializes only the documents published before this RFC 3339 time. Like `not_before`, it's only a filter. |
| `resource` | Object | Yes | Table the collection is materialized into. See [`bindings.resource`](#bindingsresource). |
| `fields` | Object | No | Collection fields materialized as columns. Omit it to keep the binding's live selection, such as one set in the dashboard: the provider keeps it in state without showing a diff, until you set `fields` yourself. A new binding without `fields` gets Estuary's default, `recommended = "unlimited"` (`recommended: true` in the spec). See [`bindings.fields`](#bindingsfields). |
| `disable` | Bool | No | Stops materializing the collection while keeping the binding. Defaults to `false`. |
| `priority` | Number | No | Processing order among bindings: when priorities differ, all ready documents of a higher-priority binding are processed before any of a lower one. Defaults to `0` and can be negative, such as `-1` for a binding with a large backlog. See [Processing order](https://docs.estuary.dev/concepts/materialization/#processing-order). |
| `backfill` | Object | No | Backfill control of the binding. See [`bindings.backfill`](#bindingsbackfill). |
| `on_incompatible_schema_change` | String | No | Overrides the materialization's `on_incompatible_schema_change` for this binding: `backfill`, `disableBinding`, `disableTask` or `abort`. |
| `name` | String | Read-only | Collection of the binding, shown in every plan so you can tell which binding changes. |
| `resource_path` | List of String | Read-only | Resource path Estuary identifies the binding by, such as its database, schema and table, as in the dashboard. See [Bindings](../../../docs/guides/bindings.md). |

### `bindings.backfill`

Backfill control of the binding. See [Backfill Control](../../../docs/guides/backfills.md#backfill-control).

| Attribute | Type | Required | Description |
|-----------|------|----------|-------------|
| `trigger` | Number | No | Set or raise it to backfill the binding: truncate the table and materialize the whole collection again. Setting it on a binding Estuary doesn't have yet, when the materialization is created, or in the first apply after an import, backfills nothing, while setting it on an existing binding Terraform takes over backfills it. At least 1, can't be lowered, and can't be set or raised on a disabled binding. See [Backfill Control](../../../docs/guides/backfills.md#backfill-control). |

### `bindings.resource`

| Attribute | Type | Required | Description |
|---|---|---|---|
| `table` | String | Yes | Name of the table. Names differing only in case are the same table. |
| `schema` | String | No | Schema of the table, overriding `config.schema`. Omitted, it keeps the live one, and a new binding gets the one `target_naming` names, as in the dashboard, or the endpoint default without `target_naming`. |
| `delta_updates` | Bool | No | Appends changes instead of merging them into one row per key. Defaults to `false`. Switching from `true` to `false` requires a backfill. See [Delta Updates](https://docs.estuary.dev/reference/Connectors/materialization-connectors/motherduck/#delta-updates). |

Changing the table or schema moves the binding to a new table. The connector reads the collection from the beginning and leaves the previous table in place.

For a change that requires a backfill, set or raise `bindings.backfill.trigger` in the same change. To backfill every enabled binding, use the materialization's `backfill.trigger` instead. See [Backfill Control](../../../docs/guides/backfills.md#backfill-control).

### `bindings.fields`

| Attribute | Type | Required | Description |
|---|---|---|---|
| `recommended` | String | Yes | Depth of the fields selected by default: `"0"` selects only the root document and the required fields, such as the collection key, `"1"` the top-level fields, `"2"` the second-level fields too, and so on, and `"unlimited"` every field. |
| `require` | Set of Strings | No | Fields always materialized, whatever `recommended` selects. |
| `exclude` | List of Strings | No | Fields never materialized. |
| `group_by` | List of Strings | No | Fields keying the table instead of the collection key. Only fields with a scalar type (boolean, integer or string) can be keys, and changing them backfills the binding. See [Group-by keys](https://docs.estuary.dev/guides/customize-materialization-fields/#group-by-keys). |

See [Field Selection](../../../docs/guides/bindings.md#field-selection) for examples and how `flow_document` is selected.
