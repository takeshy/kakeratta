mock_provider "google" {}

variables { bundle_object = "bootstrap/original.tar.gz" }

run "existing_apps_remain_the_default" {
  command = plan
  assert {
    condition     = toset(keys(google_compute_backend_service.apps)) == toset(["gemihub", "kakeratta", "geo"])
    error_message = "No additional runtime should be enabled by default."
  }
}

run "additional_app_gets_a_separate_backend_and_identity" {
  command = plan
  variables {
    additional_bundle_object  = "extensions/reviewed-bundle.tar.gz"
    additional_build_accounts = ["omaiweb-build@example.iam.gserviceaccount.com"]
    additional_apps = {
      omaiweb = {
        account       = "omaiweb-run@example.iam.gserviceaccount.com"
        project       = "example"
        network_index = 4
        port          = 8105
        memory        = "768m"
        image         = "registry/omaiweb:bootstrap"
        hosts         = ["omaiweb.example.com", "*.shops.omaiweb.example.com"]
        env           = { PORT = "8080" }
        secrets       = {}
      }
    }
  }
  assert {
    condition     = length(google_compute_backend_service.apps) == 4 && google_compute_backend_service.apps["omaiweb"].enable_cdn == false
    error_message = "The additional backend must be created without caching authenticated application responses."
  }
  assert {
    condition     = google_service_account_iam_member.runtime["omaiweb"].service_account_id == "projects/example/serviceAccounts/omaiweb-run@example.iam.gserviceaccount.com"
    error_message = "The VM must impersonate the dedicated additional identity."
  }
  assert {
    condition     = google_compute_instance.apps.name == "shared-apps" && google_compute_instance.apps.machine_type == "e2-medium"
    error_message = "Adding an app must retain the existing VM and capacity settings."
  }
}
