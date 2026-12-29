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

variable "aws_secret_access_key" {
  type      = string
  sensitive = true
}

# A Google Cloud Storage staging bucket, following a capture and declaring two tables.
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

# An Amazon S3 staging bucket, with hard deletes.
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
