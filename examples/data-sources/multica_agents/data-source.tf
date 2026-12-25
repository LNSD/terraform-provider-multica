data "multica_runtime" "laptop" {
  name = "laptop"
}

data "multica_agents" "on_laptop" {
  runtime_id = data.multica_runtime.laptop.id
}

output "agents_on_laptop" {
  value = data.multica_agents.on_laptop.agents[*].name
}
