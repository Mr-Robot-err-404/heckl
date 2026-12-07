export type Repo = {
  ID: number
  Owner: string
  Name: string
  AddedAt: string
}

export type GitHubUser = {
  login: string
  avatar: string
}

export type PRReviewSummary = {
  prNumber: number
  status: "done" | "error"
  createdAt: string
  concernCount: number
  highCount: number
}

export type PR = {
  Owner: string
  Repo: string
  Number: number
  Title: string
  Body: string
  State: string
  Merged: boolean
  Author: string
  AuthorAvatar: string
  HtmlUrl: string
  Draft: boolean
  CreatedAt: string
  UpdatedAt: string
  baseSha?: string
  baseRef?: string
  headSha?: string
  headRef?: string
  requestedReviewers?: GitHubUser[]
  approvals?: GitHubUser[]
  changesRequested?: GitHubUser[]
  viewerApproved: boolean
  viewerHasReviewed: boolean
  review?: PRReviewSummary
}

export type RecentPRFilter = {
  organizations: string[]
  repositories: string[]
}

export type RecentPRPage = {
  pullRequests: PR[]
  unavailable?: string[]
}

export type PRFile = {
  Sha: string
  Filename: string
  Status: string
  Additions: number
  Deletions: number
  Changes: number
  Patch: string
}

export type PRDetail = {
  pr: PR
  files: PRFile[]
}

export type Tab = "description" | "files" | "conversation"

export type ReviewStatus = "pending" | "running" | "done" | "error" | "cancelled"

export type ReviewStage = {
  name: string
  status: ReviewStatus
  startedAt?: string
  endedAt?: string
  durationMs: number
  detail?: string
  error?: string
}

export type ReviewAgent = {
  name: string
  status: ReviewStatus
  stages: ReviewStage[]
  error?: string
  summary?: string
  durationMs: number
  opencodeSessionPath?: string
}

export type Concern = {
  agent: string
  file: string
  line?: number
  side?: "additions" | "deletions"
  severity: "low" | "medium" | "high"
  title: string
  body: string
}

export type RankedConcern = Concern & { rank: number }

export type ConcernTarget = {
  file: string
  line: number
  side: "additions" | "deletions"
  rank: number
}

export type FileTarget = {
  file: string
  nonce: number
}

export type ReviewerNote = {
  id: number
  body: string
  state?: string
  file?: string
  line?: number
  side?: "additions" | "deletions"
  outdated?: boolean
  reply?: boolean
  url?: string
  createdAt: string
}

export type ReviewerThread = {
  user: GitHubUser
  bot?: boolean
  state?: string
  notes: ReviewerNote[]
}

export type ConversationThread = {
  kind: "comment" | "review" | "file"
  comments: {
    id: number
    user: { login: string; avatar_url: string }
    body: string
    html_url: string
    created_at: string
    path?: string
    line?: number
    original_line?: number
    state?: string
  }[]
}

export type ReviewHistoryRow = {
  id: number
  owner: string
  repo: string
  prNumber: number
  headSha: string
  summary: string
  status: "done" | "error"
  error?: string
  durationMs: number
  createdAt: string
  concernCount: number
  highCount: number
  mediumCount: number
  lowCount: number
  opencodeSessionPath?: string
}

export type ReviewHistoryPage = {
  sessions: ReviewHistoryRow[]
  hasMore: boolean
}

export type Review = {
  id: string
  owner: string
  repo: string
  prNumber: number
  headSha: string
  status: ReviewStatus
  stages: ReviewStage[]
  agents: ReviewAgent[]
  sessionId?: number
  opencodeSessionPath?: string
  summary?: string
  concerns: Concern[]
  error?: string
  startedAt: string
  endedAt?: string
}

export type AgentConfig = {
  name: string
  model: string
  prompt: string
  defaultModel: string
}

export type ModelOption = {
  ref: string
  name: string
  provider: string
}

export type AgentConfigPage = {
  agents: AgentConfig[]
  models: ModelOption[]
}

export type TmuxPick = {
  file: string
  line?: number
}

export type TmuxSession = {
  session: string
  attach: string
  opened: string[]
  skipped?: string[]
}

export type TmuxWorkflow = {
  id: string
  status: "running" | "ready" | "error"
  steps: { name: "fetch" | "checkout" | "setup" | "tmux"; status: "pending" | "running" | "done" | "error" }[]
  output: string
  error?: string
  result?: TmuxSession
}

export type TmuxLiveSession = {
  session: string
  attach: string
  windows: number
  worktree: string
  headSha: string
}

export type TmuxRow = {
  owner: string
  repo: string
  prNumber: number
  session: string
  attach: string
  windows: number
  worktree: string
  headSha: string
  createdAt: string
  live: boolean
}

export type Notification = {
  id: string
  reason: string
  title: string
  owner: string
  repo: string
  prNumber: number
  updatedAt: string
  state?: "open" | "draft" | "closed" | "merged"
  activityActor?: string
  activityBody?: string
}

export type TmuxRef = {
  owner: string
  repo: string
  prNumber: number
}

export type DiffBlobFile = {
  name: string
  contents: string
}

export type DiffBlob = {
  oldFile: DiffBlobFile | null
  newFile: DiffBlobFile | null
}

export type DiffSide = {
  sha: string
  ref: string
}

export type DiffSides = {
  base: DiffSide
  head: DiffSide
}

export type DiffPrefetch = {
  base: DiffSide & { paths: string[] }
  head: DiffSide & { paths: string[] }
}
export type RepoConfig = {
  repo: string
  setupCommand: string
  notes: string
  status: string
  error: string
  request: string
  activity: string
  setupSaved: boolean
}
