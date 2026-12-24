// The sub-agents of a step (with.agents): the definitions Claude Code takes
// with --agents, from a file beside the system prompt, outside the working
// folder. The plugin passes no .claude/agents: it runs Claude Code without
// the project's settings, which would load the repository's own agents,
// hooks and CLAUDE.md with them; so the repository's files stay as they are
// and nothing of these enters its commit. A sub-agent has never more than
// the step: its tools, among those its definition names, its gosidian's
// MCP, its model.
import { AGENT_TOOL } from "./events.ts";
import { StepError } from "./files.ts";
import { compareVersions } from "./versions.ts";

// AgentSetting is a sub-agent as the node gets it.
export interface AgentSetting {
  name: string;
  description: string;
  prompt: string;
  // tools narrow the step's; none: all of them.
  tools?: string[];
}

// SubAgent is a sub-agent as the step runs it; left_out are the tools it
// names and the step does not have.
export interface SubAgent extends AgentSetting {
  tools: string[];
  left_out: string[];
}

// The first version of Claude Code whose --agents reads a file in print
// mode; the one model of every sub-agent (buildEnv) came before, 2.1.257.
export const AGENTS_FROM = "2.1.281";

// subAgentsOf gives each sub-agent of a step its tools: those of the step
// (tools, and mcp, the prefix of its MCP server's, when it has one) that the
// sub-agent names, or all of them. Never Agent: one level.
export function subAgentsOf(agents: AgentSetting[], tools: string[], mcp?: string): SubAgent[] {
  const seen = new Set<string>();
  const has = [...tools.filter((t) => t !== AGENT_TOOL), ...(mcp ? [`${mcp}*`] : [])];
  return agents.map((a) => {
    if (seen.has(a.name)) throw new StepError(`with.agents: two agents are named ${a.name}`);
    seen.add(a.name);
    const may = (t: string) => has.includes(t) || Boolean(mcp && t.startsWith(mcp));
    const got = a.tools ? a.tools.filter(may) : has;
    if (!got.length) {
      const step = has.join(", ") || "none";
      throw new StepError(a.tools ? `with.agents: ${a.name}: none of its tools (${a.tools.join(", ")}) is among the step's (${step})` : `with.agents: ${a.name}: the step has no tools to give it`);
    }
    return { ...a, tools: got, left_out: (a.tools ?? []).filter((t) => !may(t)) };
  });
}

// checkAgentsVersion refuses sub-agents on a version of Claude Code that
// does not take them.
export function checkAgentsVersion(version: string): void {
  if (compareVersions(version, AGENTS_FROM) < 0) {
    throw new StepError(`with.agents needs Claude Code ${AGENTS_FROM} or later, and ${version} is in use: run the node update`);
  }
}

// agentsFile is what --agents reads. Only these fields: a definition's
// permissions, MCP servers, hooks or model would be the sub-agent's own.
export function agentsFile(agents: SubAgent[], maxTurns: number, promptOf: (a: SubAgent) => string): string {
  return JSON.stringify(Object.fromEntries(agents.map((a) => [a.name, { description: a.description, prompt: promptOf(a), tools: a.tools, maxTurns }])));
}

// agentsEnv keeps Claude Code to the step's sub-agents: every one on the
// step's model, whatever Claude asks for as it starts one; no agent of
// Claude Code's own, no copy of the conversation, none left in the
// background when the answer comes, none that starts others.
export function agentsEnv(model: string): Record<string, string> {
  return {
    CLAUDE_CODE_SUBAGENT_MODEL: model,
    CLAUDE_CODE_SUBAGENT_MODEL_FORCE: "1",
    CLAUDE_AGENT_SDK_DISABLE_BUILTIN_AGENTS: "1",
    CLAUDE_CODE_FORK_SUBAGENT: "0",
    CLAUDE_CODE_DISABLE_BACKGROUND_TASKS: "1",
    CLAUDE_CODE_MAX_SUBAGENT_SPAWN_DEPTH: "1",
  };
}
