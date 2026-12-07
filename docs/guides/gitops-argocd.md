---
page_title: "GitOps with Argo CD and Crossplane"
subcategory: ""
description: |-
  Reconcile a Multica workspace continuously from Git with Argo CD and a Crossplane OpenTofu Workspace.
---

# GitOps with Argo CD and Crossplane

For teams that already run Kubernetes and Argo CD. Argo CD syncs Crossplane objects from Git, and Crossplane's
[`provider-opentofu`](https://marketplace.upbound.io/providers/upbound/provider-opentofu) (or
`provider-terraform`) runs the Multica module on every poll. A change made in Multica outside Git is reverted on
the next reconcile, so drift is corrected rather than only reported.

## Layout

```
modules/agents/          plain HCL module using multica_* resources
crossplane/
  providerconfig.yaml    provider, state backend, state encryption
  workspace-agents.yaml  one Workspace per module
argocd/application.yaml  Argo CD Application syncing crossplane/
```

Use one `Workspace` per module, not one per Multica object. A Crossplane provider with one custom resource per
Multica object (generated with Upjet) is out of scope: it would be a second provider to maintain.

## The module

An ordinary module. Provider settings are not in it; the ProviderConfig adds them.

```terraform
# The module the Workspace runs. Provider settings come from the
# ProviderConfig (see providerconfig.yaml); the token from MULTICA_TOKEN.
variable "runtime" {
  type        = string
  description = "Name of the Multica runtime the agents run on."
}

data "multica_runtime" "this" {
  name = var.runtime
}

resource "multica_agent" "reviewer" {
  name        = "Reviewer"
  description = "Reviews pull requests."
  runtime_id  = data.multica_runtime.this.id
}
```

## Provider, state and encryption

The `ProviderConfig` writes `configuration` next to the module. It holds the `multica` provider block, a
`kubernetes` state backend (one state Secret per Workspace) and OpenTofu state encryption, so the state Secret is
unreadable without the passphrase. Any other backend with locking works too.

```yaml
# Shared by every Workspace that manages the Multica workspace.
# `configuration` is HCL written next to the module: provider, state backend
# and state encryption. The kubernetes backend keeps one state Secret per
# Workspace (named after it) in the provider's namespace.
apiVersion: opentofu.upbound.io/v1beta1
kind: ProviderConfig
metadata:
  name: multica
spec:
  configuration: |
    terraform {
      required_providers {
        multica = {
          source = "LNSD/multica"
        }
      }
      backend "kubernetes" {
        secret_suffix     = "multica"
        namespace         = "crossplane-system"
        in_cluster_config = true
      }
      # Key from TF_VAR_state_passphrase, set by the Workspace from a Secret.
      encryption {
        key_provider "pbkdf2" "main" {
          passphrase = var.state_passphrase
        }
        method "aes_gcm" "main" {
          keys = key_provider.pbkdf2.main
        }
        state {
          method   = method.aes_gcm.main
          enforced = true
        }
      }
    }

    variable "state_passphrase" {
      type      = string
      sensitive = true
    }

    provider "multica" {
      server_url = "https://multica.example.com"
      workspace  = "my-workspace"
    }
```

## The Workspace

The Multica token and the state passphrase come from a Kubernetes Secret through `env`. Create that Secret out of
band or with a secrets operator; never commit it.

```yaml
# One Workspace per module. Crossplane runs `tofu apply` on every poll, so a
# change made in Multica outside Git is reverted.
apiVersion: opentofu.upbound.io/v1beta1
kind: Workspace
metadata:
  name: multica-agents
spec:
  providerConfigRef:
    name: multica
  forProvider:
    source: Remote
    module: git::https://github.com/example/multica-infra.git//modules/agents?ref=main
    vars:
      - key: runtime
        value: my-runtime
    env:
      - name: MULTICA_TOKEN
        secretKeyRef:
          namespace: crossplane-system
          name: multica-credentials
          key: token
      - name: TF_VAR_state_passphrase
        secretKeyRef:
          namespace: crossplane-system
          name: multica-credentials
          key: state-passphrase
```

## The Argo CD Application

```yaml
# Argo CD syncs the Crossplane objects (ProviderConfig and Workspaces) from Git.
# The Secret multica-credentials is created out of band, or by a secrets
# operator such as External Secrets; never commit it.
apiVersion: argoproj.io/v1alpha1
kind: Application
metadata:
  name: multica
  namespace: argocd
spec:
  project: default
  source:
    repoURL: https://github.com/example/multica-infra.git
    targetRevision: main
    path: crossplane
  destination:
    server: https://kubernetes.default.svc
  syncPolicy:
    automated:
      prune: true
      selfHeal: true
```

A merged change to `modules/` reaches Multica on the Workspace's next poll; a change to `crossplane/` on Argo CD's
next sync. Review happens on the pull request: there is no plan step, so check changes with `tofu plan` locally
or in CI before merging.

The provider is not published to a registry yet. Until it is, build a `provider-opentofu` runtime image that ships
the provider in a `filesystem_mirror`.

## Argo CD or a CI pipeline

The [Terragrunt example](https://github.com/LNSD/terraform-provider-multica/tree/main/examples/terragrunt) runs
`plan` on a pull request and `apply` on merge from GitHub Actions.

| | Argo CD + Crossplane | CI pipeline |
|---|---|---|
| Needs | A Kubernetes cluster with Argo CD and Crossplane | A CI runner and a remote state backend |
| Apply | Continuous, on every poll | Once, on merge |
| Drift | Reverted automatically | Found only by the next run |
| Plan review | Run separately before merging | Posted on the pull request |

Pick Argo CD when you already run Kubernetes and want Multica kept in line with Git continuously. Pick a CI
pipeline when you have no cluster, or want every apply gated on a reviewed plan.
