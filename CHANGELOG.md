## 0.1.0 (December 7, 2026)

NOTES:

* Supports Multica v0.12.0 and later on the v0.12, v0.13 and v0.14 release lines.
* Tested with Terraform 1.17 and OpenTofu 1.13. Write-only attributes need Terraform or OpenTofu 1.11 or later, import by identity needs 1.12 of either, and `terraform query` needs Terraform 1.14 (OpenTofu has no equivalent).

FEATURES:

* **New Resource:** `multica_agent`: An AI agent in the Multica workspace.
* **New Resource:** `multica_agent_mcp_server`: Assigns an MCP server of the workspace library (multica_mcp_server) to an agent.
* **New Resource:** `multica_autopilot`: An autopilot in the Multica workspace: work an agent or squad does on its triggers.
* **New Resource:** `multica_doc`: A doc in the Multica knowledge base.
* **New Resource:** `multica_doc_folder`: A folder in the Multica knowledge base.
* **New Resource:** `multica_file`: A file uploaded to the Multica workspace, for example an image to use as an agent's avatar_url.
* **New Resource:** `multica_issue_status`: A custom issue status in the Multica workspace.
* **New Resource:** `multica_label`: A label in the Multica workspace, attachable to issues, agents or skills.
* **New Resource:** `multica_mcp_server`: An MCP server in the workspace library.
* **New Resource:** `multica_project`: A project in the Multica workspace.
* **New Resource:** `multica_property`: A custom issue property in the Multica workspace: a typed field its issues can carry.
* **New Resource:** `multica_repos`: The Git repositories registered with the Multica workspace, which its agents can check out.
* **New Resource:** `multica_runtime_profile`: A custom runtime profile: the command a machine's daemon launches for a custom runtime, and the arguments every agent on it inherits.
* **New Resource:** `multica_skill`: A skill in the Multica workspace: a SKILL.md and its supporting files.
* **New Resource:** `multica_squad`: A squad of agents and members in the Multica workspace, led by an agent.
* **New Resource:** `multica_workspace_avatar`: The picture of the Multica workspace.

* **New Data Source:** `multica_agent`: Looks up one active (not archived) agent in the workspace by name.
* **New Data Source:** `multica_agents`: Lists the active (not archived) agents in the workspace.
* **New Data Source:** `multica_autopilot`: Looks up one autopilot in the workspace by title.
* **New Data Source:** `multica_issue_status`: Looks up one active (not archived) issue status in the workspace by name, built-in or custom.
* **New Data Source:** `multica_label`: Looks up one label in the workspace by name and resource type.
* **New Data Source:** `multica_mcp_server`: Looks up one MCP server in the workspace library by name.
* **New Data Source:** `multica_member`: Looks up one member of the workspace by email.
* **New Data Source:** `multica_members`: Lists the members of the workspace.
* **New Data Source:** `multica_project`: Looks up one active (not archived) project the token can see by title.
* **New Data Source:** `multica_property`: Looks up one active (not archived) custom issue property in the workspace by name.
* **New Data Source:** `multica_runtime`: Looks up one runtime in the workspace by name, and optionally runtime_provider.
* **New Data Source:** `multica_runtimes`: Lists the runtimes in the workspace that the token can see.
* **New Data Source:** `multica_skill`: Looks up one skill in the workspace by name.
* **New Data Source:** `multica_skills`: Lists the skills in the workspace.
* **New Data Source:** `multica_squad`: Looks up one active (not archived) squad in the workspace by name.
* **New Data Source:** `multica_workspace`: Reads the workspace the provider manages (the provider's workspace setting).

* **New List Resource:** `multica_agent`
* **New List Resource:** `multica_agent_mcp_server`
* **New List Resource:** `multica_autopilot`
* **New List Resource:** `multica_doc`
* **New List Resource:** `multica_doc_folder`
* **New List Resource:** `multica_issue_status`
* **New List Resource:** `multica_label`
* **New List Resource:** `multica_mcp_server`
* **New List Resource:** `multica_project`
* **New List Resource:** `multica_property`
* **New List Resource:** `multica_runtime_profile`
* **New List Resource:** `multica_skill`
* **New List Resource:** `multica_squad`
