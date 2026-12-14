# Configuration

`skills init` creates a schema-backed `skills.json`. Most settings can be managed through `skills config` and `skills agents`; direct editing remains available with `skills config edit`.

```json
{
  "$schema": "https://raw.githubusercontent.com/akunzai/skills-manager/main/skills.schema.json",
  "version": 1,
  "settings": {
    "defaultAgents": ["claude-code"],
    "availability": {
      "agents-md": {
        "include": ["continue"]
      }
    }
  },
  "remote": {
    "akunzai/agent-skills": {
      "type": "github",
      "skills": {
        "agents-md": "skills/agents-md"
      }
    }
  },
  "local": {
    "skills-manager": {
      "type": "command",
      "command": "skills guide --install",
      "description": "Skills Manager CLI guide for AI agents"
    }
  }
}
```

`defaultAgents` lists the agents every Skill is linked into unless its
`availability` entry says otherwise. Omitted (or `null`), it defaults to
Claude Code. An explicit `[]` links no agent by default: Skills stay in the
shared directory, where universal agents read them, and a per-skill
`include` still adds an agent.

A Source served through a well-known index has `type: "well-known"`, its
`https://` base URL as `url`, each Skill mapped to its entry name in the
index, and no `branch`:

```json
"remote": {
  "developers.cloudflare.com": {
    "type": "well-known",
    "url": "https://developers.cloudflare.com",
    "skills": {
      "agents-sdk": "agents-sdk"
    }
  }
}
```

See [`skills.schema.json`](../skills.schema.json) for every field.
