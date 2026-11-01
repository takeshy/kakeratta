variable "additional_build_accounts" {
  description = "Additional build identities authorized to deploy through IAP/OS Login."
  type        = set(string)
  default     = []
}

variable "additional_apps" {
  description = "Additional isolated runtimes. Values contain settings and Secret Manager references only."
  type = map(object({
    account       = string
    project       = string
    network_index = number
    port          = number
    memory        = string
    image         = string
    hosts         = list(string)
    env           = map(string)
    secrets       = map(object({ project = string, name = string, version = string }))
  }))
  default = {}
  validation {
    condition = alltrue([for name, app in var.additional_apps :
      can(regex("^[a-z][a-z0-9-]{0,11}$", name)) &&
      !contains(["gemihub", "kakeratta", "geo"], name) &&
      app.network_index >= 4 && app.network_index <= 254 && floor(app.network_index) == app.network_index &&
      app.port >= 8105 && app.port <= 65535 && floor(app.port) == app.port &&
      length(app.hosts) > 0 && alltrue([for host in app.hosts : can(regex("^(\\*\\.)?[a-z0-9][a-z0-9.-]*\\.[a-z]{2,}$", host))])
    ])
    error_message = "Additional apps need safe names, unique networks >= 4, ports >= 8105 and DNS hostnames."
  }
  validation {
    condition = (
      length(distinct([for app in var.additional_apps : app.network_index])) == length(var.additional_apps) &&
      length(distinct([for app in var.additional_apps : app.port])) == length(var.additional_apps) &&
      length(distinct(flatten([for app in var.additional_apps : app.hosts]))) == length(flatten([for app in var.additional_apps : app.hosts]))
    )
    error_message = "Network indices, ports and hostnames must be unique across additional apps."
  }
}

variable "additional_bundle_object" {
  description = "Immutable extension object in the private shared config bucket; prepared and uploaded before plan."
  type        = string
  default     = ""
}

resource "google_secret_manager_secret_iam_member" "recovery_write" {
  count     = length(var.additional_apps) == 0 ? 0 : 1
  project   = var.project_id
  secret_id = var.runtime_secret
  role      = "roles/secretmanager.secretVersionAdder"
  member    = "serviceAccount:${google_service_account.bootstrap.email}"
}

output "additional_bundle_uri" {
  value = length(var.additional_apps) == 0 ? null : "gs://${google_storage_bucket.config.name}/${var.additional_bundle_object}"
}
