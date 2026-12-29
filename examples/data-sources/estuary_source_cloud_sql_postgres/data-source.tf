# Live bindings of a capture managed outside this configuration.
data "estuary_source_cloud_sql_postgres" "source" {
  name = "cloud-sql"
}
