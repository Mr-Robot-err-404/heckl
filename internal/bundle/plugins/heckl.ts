import type { Plugin } from "@opencode/plugin"
import { execFile } from "node:child_process"
import { promisify } from "node:util"

const run = promisify(execFile)

type ReviewFile = { path: string; diff: string }

function page(text: string, offset: number, limit: number) {
  if (offset > text.length) throw new Error(`Offset exceeds content length (${text.length}).`)
  const end = Math.min(offset + limit, text.length)
  return JSON.stringify({
    content: text.slice(offset, end),
    offset,
    nextOffset: end < text.length ? end : null,
    totalCharacters: text.length,
    startLine: text.slice(0, offset).split("\n").length,
  })
}

const readInput = {
  type: "object",
  properties: {
    file: { type: "string", description: "Exact changed-file path from the initial prompt." },
    offset: { type: "integer", minimum: 0, description: "Zero-based character offset. Default 0. Continue with nextOffset." },
    limit: { type: "integer", minimum: 1, maximum: 12000, description: "Maximum characters returned. Default 12000." },
  },
  required: ["file"],
  additionalProperties: false,
}

const concern = {
  type: "object",
  properties: {
    file: {
      type: "string",
      description: "Path exactly as it appears in the diff header.",
    },
    line: {
      type: "integer",
      description: "Line number in the file this concern is about.",
    },
    side: {
      type: "string",
      enum: ["additions", "deletions"],
      description:
        "additions if the line is added or unchanged context, deletions if it is a removed line.",
    },
    anchor: {
      type: "string",
      description:
        "The exact source text of that line, copied verbatim from the diff without the leading +/-/space marker. This is what pins the concern to a location, so copy it precisely.",
    },
    severity: { type: "string", enum: ["low", "medium", "high"] },
    title: { type: "string" },
    body: { type: "string" },
  },
  required: ["file", "line", "side", "anchor", "severity", "title", "body"],
  additionalProperties: false,
}

const report = {
  name: "report",
  options: { codemode: false },
  description:
    "Submit the finished review. Call this exactly once, as the final action. This is the only way to deliver a review - anything written as ordinary prose is discarded.",
  input: {
    type: "object",
    properties: {
      summary: {
        type: "string",
        description:
          "What this PR is trying to do, in one or two sentences. Plain and specific.",
      },
      concerns: {
        type: "array",
        items: concern,
        description:
          "Only concerns you are confident about. An empty array is a valid, complete review.",
      },
    },
    required: ["summary", "concerns"],
    additionalProperties: false,
  },
  async execute(input: unknown) {
    const args = input as { summary?: string; concerns?: unknown[] }
    const count = Array.isArray(args?.concerns) ? args.concerns.length : 0
    return { content: `Review recorded: ${count} concern${count === 1 ? "" : "s"}.` }
  },
}

export default {
  id: "heckl",
  async setup(ctx) {
    await ctx.tool.transform((editor) => {
      editor.add(report)
      for (const kind of ["diff", "file"] as const) {
        editor.add({
          name: `review_${kind}`,
          options: { codemode: false },
          description: kind === "diff"
            ? "Read a changed file's complete PR diff in pages. Follow nextOffset until null. Lockfiles are available but skipped by default."
            : "Read targeted context from a changed file at the reviewed commit, in pages. Deleted files have no head content; use review_diff instead. No access to unchanged files.",
          input: readInput,
          async execute(input, context) {
            const args = input as { file: string; offset?: number; limit?: number }
            const offset = args.offset ?? 0
            const limit = args.limit ?? 12000
            if (!Number.isSafeInteger(offset) || offset < 0 || !Number.isSafeInteger(limit) || limit < 1 || limit > 12000) {
              throw new Error("Use a non-negative integer offset and a limit between 1 and 12000.")
            }
            const session = await ctx.session.get({ sessionID: context.sessionID })
            const files = session.metadata?.hecklFiles as ReviewFile[] | undefined
            const file = Array.isArray(files) ? files.find((file) => file.path === args.file) : undefined
            if (!file) throw new Error("Only files changed in this PR are available. Use an exact path from the initial prompt.")
            if (kind === "diff") return { content: page(file.diff, offset, limit) }
            const directory = session.metadata?.hecklCheckout
            const head = session.metadata?.hecklHead
            if (typeof directory !== "string" || !directory || typeof head !== "string" || !/^[a-f0-9]{40,64}$/i.test(head)) {
              throw new Error("Changed-file context is unavailable for this review. Use review_diff.")
            }
            const result = await run("git", ["--no-pager", "show", `${head}:${file.path}`], {
              cwd: directory,
              encoding: "utf8",
              maxBuffer: 64 * 1024 * 1024,
              signal: context.signal,
            })
            if (result.stdout.includes("\0")) throw new Error("Binary file content is not available as text. Use review_diff.")
            return { content: page(result.stdout, offset, limit) }
          },
        })
      }
    })
    await ctx.session.hook("context", async (event) => {
      const session = await ctx.session.get({ sessionID: event.sessionID })
      const system = session.metadata?.hecklSystem
      if (typeof system === "string" && system.trim()) {
        event.system.push({ type: "text", text: system })
      }
    })
  },
} satisfies Plugin.Plugin
