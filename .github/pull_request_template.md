## Summary

<!-- What does this PR add/remove/fix/replace? Link the issue it closes. -->

<!-- PR title: use Conventional Commits (feat:, fix:, docs:, chore: …); it drives automated releases. -->

Closes #

## Type

- [ ] Feature
- [ ] Bug fix
- [ ] Documentation
- [ ] Refactor
- [ ] Tests / CI / build

## Changes

<!-- Bullet the concrete changes; call out user-visible CLI, schema or contract changes. -->

## Checklist

- [ ] `make check` passes locally (vet, golangci-lint, tests + coverage gate)
- [ ] Tests added or updated for the new behavior
- [ ] Docs updated where behavior or contracts changed (`README.md`, `docs/PLUGIN_STANDARD.md`)
- [ ] Anytype space schema changes are idempotent and handled by `anyplug space init`
- [ ] Plugin manifests bumped (`version`, `requires`, `install`, `howto`) when a bundled plugin changes
- [ ] No secrets, keys or generated binaries committed
