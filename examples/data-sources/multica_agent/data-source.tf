data "multica_agent" "dispatcher" {
  name = "Dispatcher"
}

output "dispatcher_runtime_id" {
  value = data.multica_agent.dispatcher.runtime_id
}
