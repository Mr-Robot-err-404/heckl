import { createSignal, For, Show } from "solid-js"
import { useActiveReviews } from "../activeReviews"
import {
  resolved,
  useRecentPRFilter,
  useRecentPRs,
  useRepos,
  useSaveRecentPRFilter,
} from "../queries"
import type { PR, RecentPRFilter } from "../types"
import { FilterIcon } from "./icons"
import { PRRow } from "./PRRow"
import { PRStateFilter } from "./PRStateFilter"

const skeletonRows = [
  { titleWidth: "68%", reviewers: Array.from({ length: 3 }) },
  { titleWidth: "52%", reviewers: Array.from({ length: 2 }) },
  { titleWidth: "76%", reviewers: Array.from({ length: 4 }) },
  { titleWidth: "61%", reviewers: Array.from({ length: 1 }) },
  { titleWidth: "44%", reviewers: Array.from({ length: 2 }) },
  { titleWidth: "71%", reviewers: Array.from({ length: 3 }) },
]

export function RecentPRPanel() {
  const [state, setState] = createSignal<"open" | "closed">("open")
  const recent = useRecentPRs(state)
  const recentData = resolved(recent)
  const filters = useRecentPRFilter()
  const filterData = resolved(filters)
  const repos = useRepos()
  const repoData = resolved(repos)
  const saveFilter = useSaveRecentPRFilter()
  const { active } = useActiveReviews()

  const rows = () => recentData()?.pullRequests ?? []
  const unavailable = () => recentData()?.unavailable ?? []
  const organizations = () => [...new Set((repoData() ?? []).map((repo) => repo.Owner))].sort()
  const filterCount = () =>
    (filterData()?.organizations.length ?? 0) + (filterData()?.repositories.length ?? 0)
  const isReviewing = (pr: PR) =>
    active().some(
      (review) => review.owner === pr.Owner && review.repo === pr.Repo && review.prNumber === pr.Number,
    )

  const toggle = (kind: keyof RecentPRFilter, value: string) => {
    const current = filterData() ?? { organizations: [], repositories: [] }
    const values = current[kind]
    saveFilter.mutate({
      ...current,
      [kind]: values.includes(value) ? values.filter((item) => item !== value) : [...values, value],
    })
  }

  return (
    <section class="recent-pr-panel">
      <div class="dashboard-head recent-pr-head">
        <h1>recent pull requests</h1>
        <RefreshButton refreshing={recent.isFetching} onRefresh={() => { void recent.refetch() }} />
        <PRStateFilter state={state()} onChange={setState} />
        <details class="recent-pr-filter">
          <summary class="topbar-btn icon-btn" title="filter pull requests" aria-label="filter pull requests">
            <FilterIcon />
            <Show when={filterCount() > 0}>
              <span class="filter-count">{filterCount()}</span>
            </Show>
          </summary>
          <div class="recent-pr-filter-menu">
            <div class="recent-pr-filter-title">hide activity from</div>
            <Show when={filters.error || repos.error}>
              <div class="input-error">{String(filters.error ?? repos.error)}</div>
            </Show>
            <For each={organizations()}>
              {(owner) => (
                <div class="recent-pr-filter-group">
                  <label>
                    <input
                      type="checkbox"
                      checked={filterData()?.organizations.includes(owner)}
                      disabled={saveFilter.isPending}
                      onChange={() => toggle("organizations", owner)}
                    />
                    <span>{owner}</span>
                  </label>
                  <For each={(repoData() ?? []).filter((repo) => repo.Owner === owner)}>
                    {(repo) => {
                      const key = `${repo.Owner}/${repo.Name}`
                      return (
                        <label class="recent-pr-filter-repo">
                          <input
                            type="checkbox"
                            checked={filterData()?.repositories.includes(key)}
                            disabled={filterData()?.organizations.includes(owner) || saveFilter.isPending}
                            onChange={() => toggle("repositories", key)}
                          />
                          <span>{repo.Name}</span>
                        </label>
                      )
                    }}
                  </For>
                </div>
              )}
            </For>
            <Show when={(repoData()?.length ?? 0) === 0 && repos.isSuccess}>
              <span class="muted">no followed repositories</span>
            </Show>
          </div>
        </details>
      </div>

      <div class="dashboard-scroll">
        <Show when={recent.error || saveFilter.error}>
          <div class="empty error">{String(recent.error ?? saveFilter.error)}</div>
        </Show>
        <Show when={unavailable().length > 0}>
          <div class="recent-pr-warning" title={unavailable().join(", ")}>
            {unavailable().length} repositories unavailable
          </div>
        </Show>

        <Show
          when={rows().length > 0}
          fallback={
            <Show when={recent.isPending} fallback={<div class="empty recent-pr-empty">no recent {state()} pull requests</div>}>
              <ul class="pr-list">
                <For each={skeletonRows}>
                  {(row) => (
                    <li class="pr-row is-skeleton">
                      <div class="pr-row-main">
                        <span class="skeleton skeleton-title" style={{ width: row.titleWidth }} />
                        <div class="pr-row-meta">
                          <span class="skeleton skeleton-repo" />
                          <span class="skeleton skeleton-number" />
                          <span class="skeleton skeleton-author" />
                        </div>
                      </div>
                      <div class="pr-status skeleton-reviewers">
                        <For each={row.reviewers}>
                          {() => <span class="skeleton skeleton-avatar" />}
                        </For>
                      </div>
                    </li>
                  )}
                </For>
              </ul>
            </Show>
          }
        >
          <ul class="pr-list" classList={{ "is-stale": recent.isFetching }}>
            <For each={rows()}>
              {(pr) => (
                <PRRow pr={pr} reviewing={isReviewing(pr)} showRepo />
              )}
            </For>
          </ul>
        </Show>
      </div>
    </section>
  )
}
import { RefreshButton } from "./RefreshButton"
