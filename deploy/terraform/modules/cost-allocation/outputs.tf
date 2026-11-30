output "orchestrator_service_account_email" {
  value = google_service_account.orchestrator.email
}

output "billing_export_dataset_id" {
  value = google_bigquery_dataset.billing_export.dataset_id
}

output "budget_alerts_topic_id" {
  value = google_pubsub_topic.budget_alerts.id
}

output "budget_alerts_subscription_id" {
  value = google_pubsub_subscription.budget_alerts_sub.id
}
