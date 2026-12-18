#!/usr/bin/env bash
set -euo pipefail

usage() {
  cat <<'USAGE'
Usage: prometheusalert-elasticsearch-setup.sh [ES_URL]

Configure PrometheusAlert runtime fields for existing and future Elasticsearch indices.
Requires curl and jq. Run with the two accompanying Elasticsearch JSON files.

Environment variables:
  ES_URL          Elasticsearch URL (default: http://localhost:9200)
  ES_USERNAME     Optional basic authentication username
  ES_PASSWORD     Optional basic authentication password
  ES_API_KEY      Optional encoded Elasticsearch API key
  ES_BACKUP_DIR   Existing-template backup directory
                  (default: ./prometheusalert-es-backups)
USAGE
}

if [[ "${1:-}" == "--help" || "${1:-}" == "-h" ]]; then
  usage
  exit 0
fi
if (( $# > 1 )); then
  usage >&2
  exit 1
fi

for command in curl jq; do
  if ! command -v "$command" >/dev/null 2>&1; then
    echo "Required command not found: $command" >&2
    exit 1
  fi
done

script_dir=$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)
es_url=${1:-${ES_URL:-http://localhost:9200}}
es_url=${es_url%/}
backup_dir=${ES_BACKUP_DIR:-./prometheusalert-es-backups}
index_pattern='prometheusalert-*'
new_template_name='prometheusalert-grafana-runtime'
mapping_file="$script_dir/prometheusalert-elasticsearch-runtime-mapping.json"
seed_file="$script_dir/prometheusalert-elasticsearch-index-template.json"

if ! jq -e '
  .runtime as $runtime
  | all(["alert_service", "alert_severity", "alert_instance", "alert_node", "alert_state", "alert_name"][];
      . as $field
      | $runtime[$field].type == "keyword"
        and ($runtime[$field].script.source | type == "string" and length > 0))
' "$mapping_file" >/dev/null; then
  echo "The runtime mapping is missing a required dashboard field (including alert_node)." >&2
  echo "Copy the latest prometheusalert-elasticsearch-runtime-mapping.json alongside this script." >&2
  exit 1
fi
if ! jq -e --slurpfile mapping "$mapping_file" '
  .template.mappings.runtime == $mapping[0].runtime
' "$seed_file" >/dev/null; then
  echo "The index template does not match the runtime mapping." >&2
  echo "Copy the latest prometheusalert-elasticsearch-index-template.json alongside this script." >&2
  exit 1
fi

work_dir=$(mktemp -d)
trap 'rm -rf "$work_dir"' EXIT

curl_options=(--silent --show-error --globoff --connect-timeout 10 --max-time 120)
if [[ -n "${ES_API_KEY:-}" ]]; then
  curl_options+=(-H "Authorization: ApiKey $ES_API_KEY")
elif [[ -n "${ES_USERNAME:-}" ]]; then
  curl_options+=(--user "$ES_USERNAME:${ES_PASSWORD:-}")
fi

# Keep the response body even when Elasticsearch returns HTTP 400 or another error.
api() {
  local method=$1 path=$2 output=$3 body=${4:-} status
  local args=("${curl_options[@]}" -X "$method" -o "$output" -w '%{http_code}')
  if [[ -n "$body" ]]; then
    args+=(-H 'Content-Type: application/json' --data-binary "@$body")
  fi
  if ! status=$(curl "${args[@]}" "$es_url$path"); then
    echo "Request failed: $method $path" >&2
    return 1
  fi
  if [[ ! "$status" =~ ^2[0-9][0-9]$ ]]; then
    echo "Elasticsearch HTTP $status: $method $path" >&2
    cat "$output" >&2
    echo >&2
    return 1
  fi
}

check_acknowledged() {
  if ! jq -e '.acknowledged == true' "$1" >/dev/null; then
    echo "Elasticsearch did not acknowledge the update:" >&2
    cat "$1" >&2
    return 1
  fi
}

# Determine the index that PrometheusAlert will create next month (UTC).
year=$(date -u +%Y)
month=$((10#$(date -u +%m)))
if (( month == 12 )); then
  year=$((year + 1))
  month=1
else
  month=$((month + 1))
fi
printf -v next_index 'prometheusalert-%04d%02d' "$year" "$month"

# ES chooses the matching composable template with the highest priority.
matching_template() {
  local index=$1 entry pattern
  while IFS= read -r entry; do
    while IFS= read -r pattern; do
      # The unquoted right-hand side intentionally uses the index pattern as a glob.
      if [[ "$index" == $pattern ]]; then
        printf '%s\n' "$entry"
        return 0
      fi
    done < <(jq -r '.index_template.index_patterns[]' <<< "$entry")
  done < <(jq -c '.index_templates | sort_by(.index_template.priority // 0) | reverse | .[]' "$work_dir/templates.json")
}

# Compare script sources and types. ES may add default script metadata to the response.
template_has_runtime() {
  jq -e --slurpfile expected "$mapping_file" '
    (.template.mappings.runtime // {}) as $actual
    | all($expected[0].runtime | to_entries[];
        . as $field
        | $actual[$field.key].type == $field.value.type
          and $actual[$field.key].script.source == $field.value.script.source)
  ' "$1" >/dev/null
}

merge_runtime() {
  jq --slurpfile expected "$mapping_file" '
    .template.mappings.runtime =
      ((.template.mappings.runtime // {}) + $expected[0].runtime)
  ' "$1"
}

echo "Elasticsearch: $es_url"
echo "Future index:  $next_index"
echo "Runtime fields: $(jq -r '.runtime | keys | join(", ")' "$mapping_file")"

echo "[1/4] Configure the effective index template"
api GET '/_index_template' "$work_dir/templates.json"
match=$(matching_template "$next_index")
if [[ -n "$match" ]]; then
  matched_name=$(jq -r '.name' <<< "$match")
  jq '.index_template' <<< "$match" > "$work_dir/existing-template.json"

  # Update dedicated PrometheusAlert templates in place. A shared template such as
  # '*' must not be modified for unrelated indices.
  if jq -e 'all(.index_patterns[]; startswith("prometheusalert"))' "$work_dir/existing-template.json" >/dev/null; then
    if template_has_runtime "$work_dir/existing-template.json"; then
      echo "Template $matched_name already contains the requested runtime fields."
    else
      merge_runtime "$work_dir/existing-template.json" > "$work_dir/updated-template.json"
      mkdir -p "$backup_dir"
      backup_file="$backup_dir/$matched_name-$(date -u +%Y%m%dT%H%M%SZ)-$$.json"
      cp "$work_dir/existing-template.json" "$backup_file"
      api PUT "/_index_template/$matched_name" "$work_dir/response.json" "$work_dir/updated-template.json"
      check_acknowledged "$work_dir/response.json"
      echo "Updated $matched_name. Backup: $backup_file"
    fi
  else
    echo "Matching template $matched_name is shared by other indices."
    echo "Creating a dedicated template with the shared template's configuration."
    cp "$work_dir/existing-template.json" "$work_dir/base-template.json"
  fi
else
  echo "No composable template matches $next_index."
  cp "$seed_file" "$work_dir/base-template.json"
fi

if [[ -f "$work_dir/base-template.json" ]]; then
  # Pick a priority above every existing composable template to rule out equal-priority
  # pattern conflicts, while limiting the new template to PrometheusAlert indices.
  if jq -e --arg name "$new_template_name" 'any(.index_templates[]; .name == $name)' "$work_dir/templates.json" >/dev/null; then
    echo "Template name $new_template_name is already in use but does not cover the future index as a dedicated template." >&2
    exit 1
  fi
  priority=$(jq '([.index_templates[].index_template.priority // 0] | max // 0) + 1 | if . < 100 then 100 else . end' "$work_dir/templates.json")
  merge_runtime "$work_dir/base-template.json" | jq --arg pattern "$index_pattern" --argjson priority "$priority" '
    .index_patterns = [$pattern] | .priority = $priority
  ' > "$work_dir/new-template.json"
  api PUT "/_index_template/$new_template_name?create=true" "$work_dir/response.json" "$work_dir/new-template.json"
  check_acknowledged "$work_dir/response.json"
  echo "Created $new_template_name with priority $priority."
fi

echo "[2/4] Update runtime fields on existing monthly indices"
mapping_path="/$index_pattern/_mapping?allow_no_indices=true&ignore_unavailable=true&expand_wildcards=open"
api GET "$mapping_path" "$work_dir/existing-mappings.json"
index_count=$(jq 'length' "$work_dir/existing-mappings.json")
if (( index_count > 0 )); then
  api PUT "$mapping_path" "$work_dir/response.json" "$mapping_file"
  check_acknowledged "$work_dir/response.json"
  echo "Updated runtime mapping on $index_count index(es)."
  api GET "$mapping_path" "$work_dir/existing-mappings.json"
  jq -e --slurpfile expected "$mapping_file" '
    length > 0 and all(to_entries[];
      (.value.mappings.runtime // {}) as $actual
      | all($expected[0].runtime | to_entries[];
        . as $field
        | $actual[$field.key].type == $field.value.type
          and $actual[$field.key].script.source == $field.value.script.source))
  ' "$work_dir/existing-mappings.json" >/dev/null
else
  echo "No existing indices; the index template will apply when the first index is created."
fi

echo "[3/4] Verify the future monthly index configuration"
api POST "/_index_template/_simulate_index/$next_index" "$work_dir/simulated-template.json"
if ! template_has_runtime "$work_dir/simulated-template.json"; then
  echo "The effective template for $next_index does not contain all requested runtime fields." >&2
  exit 1
fi
jq -r '.template.mappings.runtime | keys[]' "$work_dir/simulated-template.json"
echo "[4/4] Verify field capabilities and query existing alert records"
if (( index_count > 0 )); then
  field_names=$(jq -r '.runtime | keys | join(",")' "$mapping_file")
  api GET "/$index_pattern/_field_caps?fields=$field_names&expand_wildcards=open" "$work_dir/field-caps.json"
  if ! jq -e --slurpfile expected "$mapping_file" '
    .fields as $fields
    | all($expected[0].runtime | to_entries[];
        . as $field
        | $fields[$field.key][$field.value.type].searchable == true
          and $fields[$field.key][$field.value.type].aggregatable == true)
  ' "$work_dir/field-caps.json" >/dev/null; then
    echo "One or more runtime fields cannot be searched or aggregated." >&2
    cat "$work_dir/field-caps.json" >&2
    exit 1
  fi
  jq '{
    size: 3,
    "_source": false,
    fields: (.runtime | keys),
    query: {term: {"source.keyword": "Prometheus"}},
    sort: [{"@timestamp": "desc"}]
  }' "$mapping_file" > "$work_dir/sample-query.json"
  api POST "/$index_pattern/_search?expand_wildcards=open&allow_partial_search_results=false" \
    "$work_dir/sample-results.json" "$work_dir/sample-query.json"
  if jq -e '.hits.hits | length > 0' "$work_dir/sample-results.json" >/dev/null; then
    echo "Sample Prometheus alert fields:"
    jq '.hits.hits[] | .fields' "$work_dir/sample-results.json"
  else
    echo "No Prometheus alert records found. Check AlertRecord=1 and alert_to_es=1 if records are expected."
  fi
else
  echo "Skipped the alert query because no existing indices were found."
fi

echo "PrometheusAlert Elasticsearch configuration completed."
