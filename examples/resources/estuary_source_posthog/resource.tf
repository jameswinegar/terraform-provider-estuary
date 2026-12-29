variable "posthog_api_key" {
  type      = string
  sensitive = true
}

# Two streams, with auto discovery adding every new one.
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

# An organization on PostHog EU Cloud, with a stream backfilled every week.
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
