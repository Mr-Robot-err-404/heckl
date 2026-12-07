import type {
  ConversationThread,
  AgentConfig,
  AgentConfigPage,
  DiffBlob,
  DiffPrefetch,
  DiffSides,
  Notification,
  PR,
  PRDetail,
  RecentPRFilter,
  RecentPRPage,
  Repo,
  RepoConfig,
  Review,
  ReviewHistoryPage,
  ReviewerThread,
  TmuxLiveSession,
  TmuxPick,
  TmuxRef,
  TmuxRow,
  TmuxSession,
  TmuxWorkflow,
} from "./types"
import { reconnectingEventStream } from "./eventStream"

const BASE = "/api"

export function errText(e: unknown): string {
  return e instanceof Error ? e.message : String(e)
}

async function request(path: string, method: string, body?: unknown): Promise<Response> {
  const res = await fetch(BASE + path, {
    method,
    ...(body === undefined
      ? {}
      : { headers: { "Content-Type": "application/json" }, body: JSON.stringify(body) }),
  })
  if (!res.ok) throw new Error(await errorMessage(res, path))
  return res
}

async function errorMessage(res: Response, path: string): Promise<string> {
  const text = await res.text().catch(() => "")
  if (!text) return `${res.status} ${path}`
  try {
    const parsed = JSON.parse(text)
    if (typeof parsed?.error === "string") return parsed.error
  } catch {}
  return text.trim()
}

async function get<T>(path: string): Promise<T> {
  return (await request(path, "GET")).json()
}

async function post<T>(path: string, body: unknown): Promise<T> {
  return (await request(path, "POST", body)).json()
}

async function put<T>(path: string, body: unknown): Promise<T> {
  return (await request(path, "PUT", body)).json()
}

async function del(path: string): Promise<void> {
  await request(path, "DELETE")
}

async function getText(path: string): Promise<string> {
  return (await request(path, "GET")).text()
}

export const api = {
  orgs: {
    list: () => get<string[]>("/orgs"),
  },
  repos: {
    config: () => get<RepoConfig[]>("/repo-config"),
    askSquire: (repo: string, text: string) => post<{ status: string }>(`/repos/${repo}/squire`, { request: text }),
    cancelSquire: (repo: string) => del(`/repos/${repo}/squire`),
    list: () => get<Repo[]>("/repos"),
    listByOwner: (owner: string) => get<Repo[]>(`/repos/${owner}`),
    add: (owner: string, name: string) => post<Repo>("/repos", { owner, name }),
    remove: (owner: string, name: string) => del(`/repos/${owner}/${name}`),
  },
  prs: {
    list: (owner: string, repo: string, state: "open" | "closed" = "open") =>
      get<PR[]>(`/prs/${owner}/${repo}?state=${state}`),
    get: (owner: string, repo: string, number: number) =>
      get<PRDetail>(`/prs/${owner}/${repo}/${number}`),
    comments: (owner: string, repo: string, number: number) =>
      get<ReviewerThread[]>(`/prs/${owner}/${repo}/${number}/comments`),
    conversation: (owner: string, repo: string, number: number) =>
      get<ConversationThread[]>(`/prs/${owner}/${repo}/${number}/conversation`),
  },
  recentPRs: {
    list: (state: "open" | "closed" = "open") => get<RecentPRPage>(`/recent-prs?state=${state}`),
    filter: () => get<RecentPRFilter>("/recent-prs/filter"),
    saveFilter: (filter: RecentPRFilter) =>
      put<RecentPRFilter>("/recent-prs/filter", filter),
  },
  diff: {
    get: (owner: string, repo: string, number: number) =>
      getText(`/diff/${owner}/${repo}/${number}`),
    blob: (
      owner: string,
      repo: string,
      number: number,
      path: string,
      prev?: string,
      sides?: DiffSides,
    ) => {
      const params = new URLSearchParams({ path })
      if (prev && prev !== path) params.set("prev", prev)
      if (sides?.base.sha && sides?.head.sha) {
        params.set("baseSha", sides.base.sha)
        params.set("baseRef", sides.base.ref)
        params.set("headSha", sides.head.sha)
        params.set("headRef", sides.head.ref)
      }
      return get<DiffBlob>(`/blob/${owner}/${repo}/${number}?${params}`)
    },
    prefetch: (owner: string, repo: string, body: DiffPrefetch) =>
      request(`/prefetch/${owner}/${repo}`, "POST", body),
  },
  reviews: {
    history: (opts: { limit: number; offset: number; owner?: string; repo?: string }) => {
      const params = new URLSearchParams({
        limit: String(opts.limit),
        offset: String(opts.offset),
      })
      if (opts.owner && opts.repo) {
        params.set("owner", opts.owner)
        params.set("repo", opts.repo)
      }
      return get<ReviewHistoryPage>(`/reviews/history?${params}`)
    },
    stream: (on: {
      snapshot: (active: Review[]) => void
      review: (review: Review) => void
      connected: (connected: boolean) => void
    }) => {
      return reconnectingEventStream(
        `${BASE}/reviews/stream`,
        {
          snapshot: (data) => on.snapshot((JSON.parse(data) as Review[] | null) ?? []),
          review: (data) => on.review(JSON.parse(data) as Review),
        },
        on.connected,
      )
    },
  },
  theme: {
    get: () => get<{ theme: string; available: string[] }>("/theme"),
    set: (theme: string) => put<{ theme: string }>("/theme", { theme }),
  },
  agents: {
    list: () => get<string[]>("/agents"),
    config: () => get<AgentConfigPage>("/agents/config"),
    save: (configs: AgentConfig[]) => put<AgentConfigPage>("/agents/config", configs),
  },
  notifications: {
    list: () => get<Notification[]>("/notifications"),
    read: (ids: string[]) => post<{ read: number }>("/notifications/read", { ids }),
  },
  tmux: {
    list: () => get<TmuxRow[]>("/tmux"),
    cleanup: (sessions: TmuxRef[]) =>
      post<{ removed: number; killed: number }>("/tmux/cleanup", { sessions }),
    get: (owner: string, repo: string, number: number) =>
      get<TmuxLiveSession | null>(`/tmux/${owner}/${repo}/${number}`),
    open: (owner: string, repo: string, number: number, files: TmuxPick[], skipSetup = false) =>
      post<TmuxSession | { workflow: TmuxWorkflow }>(`/tmux/${owner}/${repo}/${number}`, { files, skipSetup }),
    workflow: (
      owner: string,
      repo: string,
      number: number,
      state: (workflow: TmuxWorkflow | null) => void,
      connected: (connected: boolean) => void,
    ) => reconnectingEventStream(
      `${BASE}/tmux/${owner}/${repo}/${number}/workflow`,
      { workflow: (data) => state(JSON.parse(data) as TmuxWorkflow | null) },
      connected,
    ),
  },
  review: {
    start: (owner: string, repo: string, number: number, agents: string[]) =>
      post<Review>(`/review/${owner}/${repo}/${number}`, { agents }),
    rerunAgent: (owner: string, repo: string, number: number, agent: string) =>
      post<Review>(`/review/${owner}/${repo}/${number}/agent/${agent}`, {}),
    cancel: (owner: string, repo: string, number: number) =>
      del(`/review/${owner}/${repo}/${number}`),
    cancelAgent: (owner: string, repo: string, number: number, agent: string) =>
      del(`/review/${owner}/${repo}/${number}/agent/${agent}`),
    stream: (
      owner: string,
      repo: string,
      number: number,
      on: {
        state: (review: Review | null) => void
        connected: (connected: boolean) => void
      },
    ) => {
      const handle = (data: string) => on.state(JSON.parse(data) as Review | null)
      return reconnectingEventStream(
        `${BASE}/review/${owner}/${repo}/${number}/stream`,
        { snapshot: handle, review: handle },
        on.connected,
      )
    },
  },
}
