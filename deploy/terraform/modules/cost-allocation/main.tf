locals {
  required_apis = toset([
    "bigquery.googleapis.com",
    "billingbudgets.googleapis.com",
    "cloudbilling.googleapis.com",
    "pubsub.googleapis.com",
    "cloudresourcemanager.googleapis.com",
    "serviceusage.googleapis.com",
    "iam.googleapis.com",
    "iamcredentials.googleapis.com",
  ])
}

resource "google_project_service" "platform_apis" {
  for_each           = local.required_apis
  project            = var.project_id
  service            = each.value
  disable_on_destroy = false
}

resource "google_service_account" "orchestrator" {
  project      = var.project_id
  account_id   = "idp-project-orchestrator"
  display_name = "IDP Project Onboarding & Cost Allocation Orchestrator"
  depends_on   = [google_project_service.platform_apis]
}

resource "google_project_iam_member" "orchestrator_project_roles" {
  for_each = toset([
    "roles/bigquery.dataViewer",
    "roles/bigquery.jobUser",
    "roles/pubsub.subscriber",
    "roles/pubsub.viewer",
    "roles/serviceusage.serviceUsageAdmin",
    "roles/resourcemanager.projectIamAdmin",
  ])
  project = var.project_id
  role    = each.value
  member  = "serviceAccount:${google_service_account.orchestrator.email}"
}

resource "google_service_account_iam_member" "workload_identity" {
  service_account_id = google_service_account.orchestrator.name
  role               = "roles/iam.workloadIdentityUser"
  member             = "serviceAccount:${var.project_id}.svc.id.goog[${var.environment}/idp-control-plane]"
}

resource "google_bigquery_dataset" "billing_export" {
  project                    = var.project_id
  dataset_id                 = "cost_allocation_billing_export"
  friendly_name              = "Central Cloud Billing Detailed Export"
  location                   = var.billing_export_location
  delete_contents_on_destroy = false
  depends_on                 = [google_project_service.platform_apis]
}

resource "google_pubsub_topic" "budget_alerts_dlq" {
  project    = var.project_id
  name       = "${var.app_name}-${var.environment}-budget-alerts-dlq"
  depends_on = [google_project_service.platform_apis]
}

resource "google_pubsub_topic" "budget_alerts" {
  project    = var.project_id
  name       = "${var.app_name}-${var.environment}-budget-alerts"
  depends_on = [google_project_service.platform_apis]
}

resource "google_pubsub_topic_iam_member" "billing_budgets_publisher" {
  project = var.project_id
  topic   = google_pubsub_topic.budget_alerts.name
  role    = "roles/pubsub.publisher"
  member  = "serviceAccount:billing-budgets@system.gserviceaccount.com"
}

resource "google_pubsub_subscription" "budget_alerts_sub" {
  project = var.project_id
  name    = "${var.app_name}-${var.environment}-budget-alerts-sub"
  topic   = google_pubsub_topic.budget_alerts.id

  ack_deadline_seconds = 30
  dead_letter_policy {
    dead_letter_topic     = google_pubsub_topic.budget_alerts_dlq.id
    max_delivery_attempts = 5
  }
}

resource "google_billing_account_iam_member" "orchestrator_billing_roles" {
  for_each = var.billing_account_id != "" ? toset([
    "roles/billing.costsManager",
    "roles/billing.user",
  ]) : toset([])
  billing_account_id = var.billing_account_id
  role               = each.value
  member             = "serviceAccount:${google_service_account.orchestrator.email}"
}

resource "google_billing_budget" "platform_threshold_alerts" {
  count           = var.billing_account_id != "" ? 1 : 0
  billing_account = var.billing_account_id
  display_name    = "${var.app_name}-${var.environment}-threshold-alerts"

  budget_filter {
    projects = ["projects/${var.project_id}"]
  }

  amount {
    last_period_amount = true
  }

  threshold_rules {
    threshold_percent = 0.8
    spend_basis       = "CURRENT_SPEND"
  }

  threshold_rules {
    threshold_percent = 1.0
    spend_basis       = "FORECASTED_SPEND"
  }

  all_updates_rule {
    pubsub_topic   = google_pubsub_topic.budget_alerts.id
    schema_version = "1.0"
  }

  depends_on = [google_project_service.platform_apis]
}
