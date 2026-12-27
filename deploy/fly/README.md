# CHASE deployment assets (coding-agent only)

`chase-core.toml` defines the Core Fly Machine without secrets. The
Provisioning CLI deploys it with `fly deploy --remote-only` after the Owner's
explicit infrastructure authorization and after per-service secrets have been
staged via stdin.

The Personal Agent and three Workers are provisioned as separate Fly Sprites
using the configured image (`CHASE_SPRITE_IMAGE`) and service env delivered
through stdin into `/home/sprite/.chase/service.env`. No secret values appear
in command arguments or repository files.

Live deployment/provisioning has not been run in this workspace; live gates
remain BLOCKED/NOT RUN until authorized platform credentials exist.
