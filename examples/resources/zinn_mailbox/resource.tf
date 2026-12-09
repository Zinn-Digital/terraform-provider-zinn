resource "zinn_mailbox" "info" {
  mail_service_id = "<mail_service_id>"
  local           = "info"
  quota_mb        = 2048
}
