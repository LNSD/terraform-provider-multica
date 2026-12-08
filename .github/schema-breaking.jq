# Lists the breaking differences between two provider schemas, one line each.
#
# Input: an array [base, head], each the output of `tofu providers schema -json`
# (or `terraform`). Run as `jq -r -s -f .github/schema-breaking.jq base.json head.json`.
# The rule is docs/code/tf-breaking-changes.md. A schema does not record
# defaults or validators, so a changed default is left to the reviewer.

# One entry per schema, attribute and block, keyed by its path:
# "resource_schemas.multica_agent.model", "provider.server_url", ...
def entries($block; $path):
  ($block.attributes // {} | to_entries[] as $attr
    | ($path + "." + $attr.key) as $attr_path
    | {key: $attr_path,
       value: {kind: "attribute",
               type: $attr.value.type,
               nested_type: ($attr.value.nested_type.nesting_mode // null),
               required: ($attr.value.required == true),
               optional: ($attr.value.optional == true),
               computed: ($attr.value.computed == true)}},
      (if $attr.value.nested_type then entries($attr.value.nested_type; $attr_path) else empty end)),
  ($block.block_types // {} | to_entries[] as $nested
    | ($path + "." + $nested.key) as $nested_path
    | {key: $nested_path,
       value: {kind: "block",
               nesting_mode: $nested.value.nesting_mode,
               min_items: ($nested.value.min_items // 0)}},
      entries($nested.value.block; $nested_path));

def entries_by_path:
  (.provider_schemas | to_entries[0].value) as $provider
  | [ {key: "provider", value: {kind: "schema", version: $provider.provider.version}},
      entries($provider.provider.block; "provider"),
      ( ("resource_schemas", "data_source_schemas", "ephemeral_resource_schemas", "list_resource_schemas") as $kind
        | $provider[$kind] // {} | to_entries[] as $schema
        | {key: ($kind + "." + $schema.key), value: {kind: "schema", version: $schema.value.version}},
          entries($schema.value.block; $kind + "." + $schema.key) ) ]
  | from_entries;

def parent_path: split(".") | .[:-1] | join(".");

.[0] as $base_schema | .[1] as $head_schema
| ($base_schema | entries_by_path) as $base
| ($head_schema | entries_by_path) as $head
| (
    # Changes to what the last release has.
    ($base | keys[]) as $path
    | $base[$path] as $old
    | $head[$path] as $new
    | if $new == null then
        "\($path): removed"
      elif $old.kind == "schema" and $new.version < $old.version then
        "\($path): schema version lowered from \($old.version) to \($new.version)"
      elif $old.kind == "attribute" and ($new.type != $old.type or $new.nested_type != $old.nested_type) then
        "\($path): type changed"
      elif $old.kind == "attribute" and $new.required and ($old.required | not) then
        "\($path): now required"
      elif $old.kind == "attribute" and ($old.optional or $old.required) and ($new.optional | not) and ($new.required | not) then
        "\($path): can no longer be set"
      elif $old.kind == "attribute" and $old.optional and $old.computed and ($new.computed | not) then
        "\($path): no longer computed, so leaving it unset plans a change"
      elif $old.kind == "block" and $new.nesting_mode != $old.nesting_mode then
        "\($path): block nesting changed"
      elif $old.kind == "block" and $new.min_items > $old.min_items then
        "\($path): needs more blocks than before"
      else
        empty
      end
  ),
  (
    # Additions an existing configuration does not satisfy. Only under a
    # schema or block the last release already has: a new resource may
    # require what it likes.
    ($head | keys[]) as $path
    | select($base[$path] == null and $base[$path | parent_path] != null)
    | $head[$path]
    | if .kind == "attribute" and .required then
        "\($path): new required attribute"
      elif .kind == "block" and .min_items > 0 then
        "\($path): new required block"
      else
        empty
      end
  )
