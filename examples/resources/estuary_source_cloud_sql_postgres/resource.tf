variable "postgres_password" {
  type      = string
  sensitive = true
}

variable "ssh_private_key" {
  type      = string
  sensitive = true
}

# Password authentication with automatic discovery.
resource "estuary_source_cloud_sql_postgres" "shop" {
  name = "cloud-sql"

  auto_discover = {
    add_new_bindings                = true
    evolve_incompatible_collections = true
  }

  config = {
    address      = "203.0.113.10:5432"
    user         = "flow_capture"
    database     = "shop"
    history_mode = false

    credentials = {
      auth_type = "UserPassword"
      password  = var.postgres_password
    }

    discovery_filters = {
      include_schemas = ["public"]
    }
  }

  bindings = [
    {
      resource = {
        namespace = "public"
        stream    = "users"
      }
    },
    {
      resource = {
        namespace = "public"
        stream    = "orders"
      }
      target = "acmeCo/shop/orders"
    },
  ]
}

# IAM authentication through the Cloud SQL Auth Proxy running on an SSH bastion.
resource "estuary_source_cloud_sql_postgres" "private" {
  name = "cloud-sql/private"

  config = {
    address      = "127.0.0.1:5432"
    user         = "estuary-capture@my-project.iam"
    database     = "shop"
    history_mode = false

    credentials = {
      auth_type                           = "GCPIAM"
      gcp_service_account_to_impersonate  = "estuary-capture@my-project.iam.gserviceaccount.com"
      gcp_workload_identity_pool_audience = "//iam.googleapis.com/projects/123456789012/locations/global/workloadIdentityPools/estuary/providers/estuary"
    }

    network_tunnel = {
      ssh_forwarding = {
        ssh_endpoint = "ssh://estuary@bastion.example.com:22"
        private_key  = var.ssh_private_key
        known_hosts  = "bastion.example.com ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAICgvE6rQYkfQGXKCdDuM5E0v1DG4uDzGqizWTZBE/9QX"
      }
    }

    advanced = {
      publication_name = "shop_publication"
      slot_name        = "shop_slot"
      sslmode          = "disable"
    }
  }

  bindings = [
    {
      resource = {
        namespace = "public"
        stream    = "payments"
      }
    },
  ]
}
