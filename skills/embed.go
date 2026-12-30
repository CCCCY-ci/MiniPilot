// Package skills embeds only the reviewed agent assets.
package skills

import "embed"

//go:embed minipilot/SKILL.md minipilot/agents/openai.yaml
var Files embed.FS
