import { createQuery, createMutation, useQueryClient } from "@tanstack/solid-query"
import { api } from "../api"
import type { DiffSides, Notification, RecentPRFilter, RepoConfig } from "../types"

const keepPrevious = <T,>(prev: T | undefined) => prev

type Settling<T> = { isSuccess: boolean; data: T | undefined }

export function resolved<T>(query: Settling<T>): () => T | undefined {
  return () => (query.isSuccess ? query.data : undefined)
}

export function useOrgs() {
  return createQuery(() => ({
    queryKey: ["orgs"],
    queryFn: api.orgs.list,
    staleTime: Infinity,
  }))
}

export function useRepos() {
  return createQuery(() => ({
    queryKey: ["repos"],
    queryFn: api.repos.list,
    staleTime: Infinity,
  }))
}

const repoConfigOptions = () => ({
  queryKey: ["repo-config"],
  queryFn: api.repos.config,
  staleTime: 0,
  refetchInterval: (query: { state: { data: RepoConfig[] | undefined } }) => query.state.data?.some((repo) => repo.status === "running") ? 1500 : false,
})

export function useRepoConfig() {
  return createQuery(repoConfigOptions)
}

export function useReposByOwner(owner: () => string) {
  return createQuery(() => ({
    queryKey: ["repos", owner()],
    queryFn: () => api.repos.listByOwner(owner()),
    enabled: !!owner(),
    staleTime: Infinity,
  }))
}

export const agentConfigKey = ["agents", "config"]

const agentConfigOptions = () => ({
  queryKey: agentConfigKey,
  queryFn: api.agents.config,
  staleTime: Infinity,
})

export function useAgentConfig() {
  return createQuery(agentConfigOptions)
}

export function useSaveAgentConfig() {
  const client = useQueryClient()
  return createMutation(() => ({
    mutationFn: api.agents.save,
    onSuccess: (page) => client.setQueryData(agentConfigKey, page),
  }))
}

export function useAddRepo() {
  const client = useQueryClient()
  return createMutation(() => ({
    mutationFn: ({ owner, name }: { owner: string; name: string }) =>
      api.repos.add(owner, name),
    onSuccess: () => {
      client.invalidateQueries({ queryKey: ["repos"] })
      client.invalidateQueries({ queryKey: ["repo-config"] })
      client.invalidateQueries({ queryKey: ["orgs"] })
      client.invalidateQueries({ queryKey: recentPRsKey })
    },
  }))
}

export function useRemoveRepo() {
  const client = useQueryClient()
  return createMutation(() => ({
    mutationFn: ({ owner, name }: { owner: string; name: string }) =>
      api.repos.remove(owner, name),
    onSuccess: () => {
      client.invalidateQueries({ queryKey: ["repos"] })
      client.invalidateQueries({ queryKey: ["repo-config"] })
      client.invalidateQueries({ queryKey: ["orgs"] })
      client.invalidateQueries({ queryKey: recentPRsKey })
    },
  }))
}

export const recentPRsKey = ["recent-prs"] as const
export const recentPRFilterKey = ["recent-prs", "filter"] as const

export function recentPRsOptions(state: "open" | "closed" = "open") {
  return {
    queryKey: [...recentPRsKey, state],
    queryFn: () => api.recentPRs.list(state),
  }
}

export function useRecentPRs(state: () => "open" | "closed" = () => "open") {
  return createQuery(() => recentPRsOptions(state()))
}

export function useRecentPRFilter() {
  return createQuery(() => ({
    queryKey: recentPRFilterKey,
    queryFn: api.recentPRs.filter,
    staleTime: Infinity,
  }))
}

export function useSaveRecentPRFilter() {
  const client = useQueryClient()
  return createMutation(() => ({
    mutationFn: api.recentPRs.saveFilter,
    onMutate: async (filter: RecentPRFilter) => {
      await client.cancelQueries({ queryKey: recentPRFilterKey })
      const previous = client.getQueryData<RecentPRFilter>(recentPRFilterKey)
      client.setQueryData(recentPRFilterKey, filter)
      return { previous }
    },
    onError: (_error, _filter, context) =>
      client.setQueryData(recentPRFilterKey, context?.previous),
    onSuccess: (filter) => client.setQueryData(recentPRFilterKey, filter),
    onSettled: () => client.invalidateQueries({ queryKey: recentPRsKey }),
  }))
}

export const historyQueryKey = ["reviews", "history"]

export const historyPageSize = 20

export function historyOptions(page: number) {
  return {
    queryKey: [...historyQueryKey, page],
    queryFn: () => api.reviews.history({ limit: historyPageSize, offset: page * historyPageSize }),
  }
}

export function repoHistoryOptions(owner: string, repo: string, page: number) {
  return {
    queryKey: [...historyQueryKey, owner, repo, page],
    queryFn: () => api.reviews.history({ owner, repo, limit: historyPageSize, offset: page * historyPageSize }),
  }
}

export const prsKey = (owner: string, repo: string) => ["prs", owner, repo] as const

export function prsOptions(owner: string, repo: string, state: "open" | "closed" = "open") {
  return {
    queryKey: [...prsKey(owner, repo), state],
    queryFn: () => api.prs.list(owner, repo, state),
  }
}

export function prDetailOptions(owner: string, repo: string, number: number) {
  return {
    queryKey: ["pr", owner, repo, number],
    queryFn: () => api.prs.get(owner, repo, number),
  }
}

export function prCommentsOptions(owner: string, repo: string, number: number) {
  return {
    queryKey: ["pr-comments", owner, repo, number],
    queryFn: () => api.prs.comments(owner, repo, number),
  }
}

export function conversationOptions(owner: string, repo: string, number: number) {
  return {
    queryKey: ["conversation", owner, repo, number],
    queryFn: () => api.prs.conversation(owner, repo, number),
    staleTime: 30_000,
  }
}

export function diffOptions(owner: string, repo: string, number: number) {
  return {
    queryKey: ["diff", owner, repo, number],
    queryFn: () => api.diff.get(owner, repo, number),
    staleTime: Infinity,
  }
}

export function blobOptions(
  owner: string,
  repo: string,
  number: number,
  path: string,
  prev?: string,
  sides?: DiffSides,
) {
  return {
    queryKey: ["blob", owner, repo, number, path, prev ?? null, sides?.head.sha ?? null],
    queryFn: () => api.diff.blob(owner, repo, number, path, prev, sides),
    staleTime: Infinity,
  }
}

export function useReviewHistory(page: () => number) {
  return createQuery(() => ({
    ...historyOptions(page()),
    placeholderData: keepPrevious,
  }))
}

export function useRepoReviewHistory(
  owner: () => string,
  repo: () => string,
  page: () => number,
) {
  return createQuery(() => ({
    ...repoHistoryOptions(owner(), repo(), page()),
    enabled: !!owner() && !!repo(),
    placeholderData: keepPrevious,
  }))
}

export function usePRs(owner: () => string, repo: () => string, state: () => "open" | "closed" = () => "open") {
  return createQuery(() => ({
    ...prsOptions(owner(), repo(), state()),
    enabled: !!owner() && !!repo(),
  }))
}

export function usePRDetail(
  owner: () => string,
  repo: () => string,
  number: () => number | null,
) {
  return createQuery(() => ({
    ...prDetailOptions(owner(), repo(), number() ?? 0),
    enabled: !!owner() && !!repo() && number() != null,
  }))
}

export function usePRComments(
  owner: () => string,
  repo: () => string,
  number: () => number | null,
) {
  return createQuery(() => ({
    ...prCommentsOptions(owner(), repo(), number() ?? 0),
    enabled: !!owner() && !!repo() && number() != null,
  }))
}

export const tmuxSessionKey = (owner: string, repo: string, number: number) =>
  ["tmux", owner, repo, number] as const

export function useTmuxSession(
  owner: () => string,
  repo: () => string,
  number: () => number | null,
) {
  return createQuery(() => ({
    queryKey: tmuxSessionKey(owner(), repo(), number() ?? 0),
    queryFn: () => api.tmux.get(owner(), repo(), number()!),
    enabled: !!owner() && !!repo() && number() != null,
    staleTime: 0,
  }))
}

export const notificationsKey = ["notifications"] as const

export function useNotifications() {
  return createQuery(() => ({
    queryKey: notificationsKey,
    queryFn: api.notifications.list,
    refetchInterval: 60_000,
    staleTime: 30_000,
  }))
}

export function useReadNotifications() {
  const client = useQueryClient()
  return createMutation(() => ({
    mutationFn: api.notifications.read,
    onMutate: (ids: string[]) => {
      client.setQueryData<Notification[]>(notificationsKey, (prev) =>
        (prev ?? []).filter((row) => !ids.includes(row.id)),
      )
    },
  }))
}

export const tmuxListKey = ["tmux", "list"] as const

export function useTmuxSessions() {
  return createQuery(() => ({
    queryKey: tmuxListKey,
    queryFn: api.tmux.list,
    staleTime: 0,
  }))
}

export function useCleanupTmux() {
  const client = useQueryClient()
  return createMutation(() => ({
    mutationFn: api.tmux.cleanup,
    onSuccess: () => client.invalidateQueries({ queryKey: ["tmux"] }),
  }))
}

export function useDiff(
  owner: () => string,
  repo: () => string,
  number: () => number | null,
) {
  return createQuery(() => ({
    ...diffOptions(owner(), repo(), number() ?? 0),
    enabled: !!owner() && !!repo() && number() != null,
  }))
}

export function usePrefetch() {
  const client = useQueryClient()
  const run = (options: Parameters<typeof client.prefetchQuery>[0]) => {
    void client.prefetchQuery(options)
  }
  return {
    prs: (owner: string, repo: string) => run(prsOptions(owner, repo)),
    prDetail: (owner: string, repo: string, number: number) =>
      run(prDetailOptions(owner, repo, number)),
    diff: (owner: string, repo: string, number: number) =>
      run(diffOptions(owner, repo, number)),
    conversation: (owner: string, repo: string, number: number) =>
      run(conversationOptions(owner, repo, number)),
    agentConfig: () => run(agentConfigOptions()),
    repoConfig: () => run(repoConfigOptions()),
    historyPage: (page: number) => run(historyOptions(page)),
    recentPRs: () => run(recentPRsOptions()),
    tmux: () => run({ queryKey: tmuxListKey, queryFn: api.tmux.list, staleTime: 0 }),
    repoHistory: (owner: string, repo: string, page: number) =>
      run(repoHistoryOptions(owner, repo, page)),
    pr: (owner: string, repo: string, number: number) => {
      run(prDetailOptions(owner, repo, number))
      run(diffOptions(owner, repo, number))
    },
  }
}
