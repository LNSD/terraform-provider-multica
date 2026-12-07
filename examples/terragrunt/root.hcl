# Included by every unit. Reads the unit's target (<target>/target.hcl) and
# generates the provider block and an isolated state file per unit.
generate "provider" {
  path      = "provider.tf"
  if_exists = "overwrite_terragrunt"
  contents  = <<-HCL
    provider "multica" {
      server_url = "${local.target.server_url}"
      workspace  = "${local.target.workspace}"
      # The token is read from MULTICA_TOKEN (ci/multica.yml sets it per target).
    }
  HCL
}

# State: one key per unit (its path below this directory).
# - TG_STATE_BUCKET set: an S3 bucket, so plan and apply on CI runners share
#   state across runs. The bucket must exist. TG_STATE_ENDPOINT points at an
#   S3-compatible server (MinIO, R2, ...) instead of AWS.
# - unset: a local file under .state/, for trying the example on one machine.
generate "backend" {
  path      = "backend.tf"
  if_exists = "overwrite_terragrunt"
  contents  = local.state_bucket == "" ? local.local_backend : local.s3_backend
}

locals {
  target = read_terragrunt_config(find_in_parent_folders("target.hcl")).locals

  state_bucket   = get_env("TG_STATE_BUCKET", "")
  state_endpoint = get_env("TG_STATE_ENDPOINT", "")
  state_key      = "${path_relative_to_include()}/terraform.tfstate"

  local_backend = <<-HCL
    terraform {
      backend "local" {
        path = "${get_parent_terragrunt_dir()}/.state/${local.state_key}"
      }
    }
  HCL

  s3_backend = <<-HCL
    terraform {
      backend "s3" {
        bucket       = "${local.state_bucket}"
        key          = "${local.state_key}"
        region       = "${get_env("AWS_REGION", "us-east-1")}"
        use_lockfile = true
        %{~if local.state_endpoint != ""}
        endpoints                   = { s3 = "${local.state_endpoint}" }
        use_path_style              = true
        skip_credentials_validation = true
        skip_region_validation      = true
        skip_requesting_account_id  = true
        %{~endif}
      }
    }
  HCL
}
