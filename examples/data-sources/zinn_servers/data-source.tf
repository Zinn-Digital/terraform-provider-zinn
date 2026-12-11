data "zinn_servers" "all" {}

output "server_names" {
  value = [for s in data.zinn_servers.all.servers : s.name]
}
