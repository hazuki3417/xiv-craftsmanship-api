# Input: fetch-metadata updated-dependencies-json; $files[0]: PR file list.
# $base_mod and $head_mod: immutable go.mod or k6 Compose contents (empty otherwise).
# Keep the original argument names for compatibility with older PR workflows.
def parse($pattern):
  if type == "string" then ([capture($pattern)] | .[0]) else null end;
def version:
  parse("^v?(?<major>[1-9][0-9]*)\\.(?<minor>0|[1-9][0-9]*)\\.(?<patch>0|[1-9][0-9]*)$");
def greater($old):
  (length > ($old | length)) or (length == ($old | length) and . > $old);
def compatible:
  . as $dep |
  ($dep.prevVersion | version) as $old | ($dep.newVersion | version) as $new |
  $old != null and $new != null and $old.major == $new.major and
  (if $old.minor == $new.minor then
     $dep.updateType == "version-update:semver-patch" and ($new.patch | greater($old.patch))
   else
     $dep.updateType == "version-update:semver-minor" and ($new.minor | greater($old.minor))
   end);
def known_dependency:
  type == "object" and (.dependencyName | type == "string" and length > 0) and
  (.dependencyType == "direct:production" or .dependencyType == "direct:development") and
  .maintainerChanges == false;
def changed_lines($prefix):
  [.patch | split("\n")[] | select(startswith($prefix)) | .[1:]];
def complete_patch:
  .status == "modified" and (.patch | type == "string") and
  (.additions | type == "number" and . > 0) and .additions == .deletions and
  ((changed_lines("+") | length) == .additions) and
  ((changed_lines("-") | length) == .deletions);
# Only recognize uncommented, stable-version require directives. Track block
# names so entries in exclude/replace/retract blocks cannot be mistaken for requires.
def go_requirements:
  split("\n") as $lines |
  reduce range(0; $lines | length) as $i ({block: null, refs: []};
    $lines[$i] as $line |
    ($line | parse("^[ \\t]*(?<directive>[a-z]+)[ \\t]+\\([ \\t]*(?://.*)?$")) as $start |
    if $start != null then .block = $start.directive
    elif ($line | test("^[ \\t]*\\)[ \\t]*(?://.*)?$")) then .block = null
    elif .block == "require" or (.block == null and ($line | test("^[ \\t]*require[ \\t]+"))) then
      ($line | parse("^(?<prefix>[ \\t]*require[ \\t]+|[ \\t]+)(?<name>[A-Za-z0-9._~+-]+(?:/[A-Za-z0-9._~+-]+)+)(?<separator>[ \\t]+)v(?<version>[1-9][0-9]*\\.(?:0|[1-9][0-9]*)\\.(?:0|[1-9][0-9]*))$")) as $ref |
      if $ref != null then .refs += [$ref + {line: $i}] else . end
    else . end) | .refs;
def go_mod_matches($deps; $mod_file):
  ($base_mod | split("\n")) as $lines |
  ($base_mod | go_requirements) as $refs |
  ($deps | map(. as $dep |
    [$refs[] | select(.name == $dep.dependencyName and .version == ($dep.prevVersion | sub("^v"; "")))] |
    if length == 1 then .[0] + {new_version: ($dep.newVersion | sub("^v"; ""))} else null end)) as $updates |
  if all($updates[]; . != null) and (($updates | map(.line) | unique | length) == ($deps | length)) then
    (reduce $updates[] as $u ($lines;
      .[$u.line] = ($u.prefix + $u.name + $u.separator + "v" + $u.new_version))) as $expected |
    ($expected | join("\n")) == $head_mod and
    ($mod_file | changed_lines("-") | sort) == ($updates | map($lines[.line]) | sort) and
    ($mod_file | changed_lines("+") | sort) == ($updates | map($expected[.line]) | sort)
  else false end;
def go_files($deps):
  (map(.filename) | sort) as $names |
  ($names == ["go.mod"] or $names == ["go.mod", "go.sum"]) and
  all(.[]; .status == "modified" and .previous_filename == null) and
  any(.[]; .filename == "go.mod" and complete_patch and .additions == ($deps | length)) and
  go_mod_matches($deps; (map(select(.filename == "go.mod")) | .[0]));
def action_ref:
  parse("^(?<prefix>[ \\t]*(?:- )?uses:[ \\t]*)(?<name>[A-Za-z0-9_.-]+/[A-Za-z0-9_./-]+)@(?<sha>[0-9a-f]{40})[ \\t]*(?:#.*)?$");
def action_file($names):
  if complete_patch and .previous_filename == null and
    (.filename | test("^\\.github/(workflows/[^/]+\\.ya?ml|actions/.+/action\\.ya?ml)$")) and
    .filename != ".github/workflows/dependabot-policy.yml" then
    (changed_lines("-") | map(action_ref)) as $old |
    (changed_lines("+") | map(action_ref)) as $new |
    all(range(0; $old | length); . as $i |
      $old[$i] != null and $new[$i] != null and
      $old[$i].prefix == $new[$i].prefix and $old[$i].name == $new[$i].name and
      $old[$i].sha != $new[$i].sha and ($names | index($old[$i].name) != null))
  else false end;
# Only the pinned tag of the existing k6 service may change. Check the entire
# file in addition to the PR patch; matching image lines elsewhere are insufficient.
def k6_compose_files($dep):
  if length != 1 then false
  else .[0] as $file |
    ("    image: grafana/k6:" + $dep.prevVersion) as $old |
    ("    image: grafana/k6:" + $dep.newVersion) as $new |
    ($base_mod | split("\n")) as $lines |
    [$lines | to_entries[] | select(.value == "  k6:") | .key] as $services |
    if ($file.filename == "tests/api-contract/compose.yaml" and
        $file.previous_filename == null and ($file | complete_patch) and
        $file.additions == 1 and
        ($dep.prevVersion | startswith("v") | not) and
        ($dep.newVersion | startswith("v") | not) and
        ($services | length) == 1 and
        $lines[$services[0] + 1] == $old and
        ([$lines[] | select(. == $old)] | length) == 1) then
      ($lines | .[$services[0] + 1] = $new | join("\n")) == $head_mod and
      ($file | changed_lines("-")) == [$old] and
      ($file | changed_lines("+")) == [$new]
    else false end
  end;
. as $deps | $files[0] as $changed |
if ($deps | type != "array" or length == 0) or ($changed | type != "array" or length == 0) then false
elif ($deps | all(.[]; known_dependency and .packageEcosystem == "go_modules" and .directory == "/" and compatible)) then
  $changed | go_files($deps)
elif ($deps | all(.[]; known_dependency and .packageEcosystem == "github_actions" and .directory == "/" and .dependencyName != "dependabot/fetch-metadata" and compatible)) then
  ($deps | map(.dependencyName) | unique) as $names |
  ($changed | all(.[]; action_file($names))) and
  (($changed | map(changed_lines("+") | map(action_ref) | map(.name)) | add | unique) == $names)
elif ($deps | length == 1 and all(.[]; known_dependency and
  .packageEcosystem == "docker_compose" and .directory == "/tests/api-contract" and
  .dependencyName == "grafana/k6" and compatible)) then
  $changed | k6_compose_files($deps[0])
else false end
