# servicesctl

CLI validating `popcan-app/services` patch invariants, build/packaging script rules, and clean application against upstream `microg/GmsCore` tags.

Subcommands:
- `check-recipe <dir>`: offline invariant validation of scripts and `patches/*.patch`
- `check-apk <apk>...`: fails when a class other than `QuietLog` can write content to the Android log
- `verify-upstream <dir> [--tag v0.3.x.y]`: downloads only touched files from `raw.githubusercontent.com/microg/GmsCore` and runs `git apply --check`
- `resolve [target] [arches]`: reads GitHub git refs JSON from stdin or fetches matching tags and prints resolved matrix entries
