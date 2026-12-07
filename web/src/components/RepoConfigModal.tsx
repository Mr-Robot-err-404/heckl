import { createSignal, For, Show } from "solid-js"
import { createMutation, useQueryClient } from "@tanstack/solid-query"
import { api } from "../api"
import { resolved, useRemoveRepo, useRepoConfig } from "../queries"
import type { RepoConfig } from "../types"
import { CheckIcon, CloseIcon } from "./icons"

export function RepoConfigModal(props: { initialRepo: string; onClose: () => void }) {
  const config = useRepoConfig()
  const rows = resolved(config)
  const [selected, setSelected] = createSignal(props.initialRepo)
  const current = () => rows()?.find((row) => row.repo === selected()) ?? rows()?.[0]
  const client = useQueryClient()
  const remove = useRemoveRepo()
  const [deleting, setDeleting] = createSignal("")
  const [requests, setRequests] = createSignal<Record<string, string>>({})
  const [previousScripts, setPreviousScripts] = createSignal<Record<string, string>>({})
  const request = () => requests()[current()?.repo ?? ""] ?? ""
  const running = () => current()?.status === "running"
  const ask = createMutation(() => ({
    mutationFn: (input: { repo: string; text: string }) => api.repos.askSquire(input.repo, input.text),
    onMutate: (input) => {
      const script = rows()?.find((row) => row.repo === input.repo)?.setupCommand
      if (script !== undefined) setPreviousScripts((previous) => ({ ...previous, [input.repo]: script }))
    },
    onSuccess: (_, input) => {
      setRequests((previous) => ({ ...previous, [input.repo]: "" }))
      return client.invalidateQueries({ queryKey: ["repo-config"] })
    },
  }))
  const cancel = createMutation(() => ({
    mutationFn: (repo: string) => api.repos.cancelSquire(repo),
    onSuccess: () => client.invalidateQueries({ queryKey: ["repo-config"] }),
  }))
  const starting = () => ask.isPending && ask.variables?.repo === current()?.repo
  const saved = () => !starting() && current()?.setupSaved
  const updated = () => {
    const row = current()
    return !!row && saved() && previousScripts()[row.repo] !== undefined && previousScripts()[row.repo] !== row.setupCommand
  }

  return (
    <div class="modal-backdrop" onClick={props.onClose}>
      <div class="modal repo-config-modal" role="dialog" aria-modal="true" aria-labelledby="repo-config-title" onClick={(event) => event.stopPropagation()}>
        <div class="modal-head">
          <span class="review-panel-title" id="repo-config-title">repo config</span>
          <button class="modal-close" title="close" aria-label="close" onClick={props.onClose}><CloseIcon /></button>
        </div>
        <Show when={config.error}>
          <div class="review-error">{String(config.error)}</div>
        </Show>
        <Show when={rows()} fallback={<div class="modal-body muted">{config.isPending ? "loading..." : "could not load repo config"}</div>}>
          <Show when={rows()?.length} fallback={<div class="modal-body muted">no repos configured</div>}>
            <div class="repo-config-layout">
              <nav class="repo-config-sidebar" aria-label="repository configuration">
                <For each={rows()}>
                  {(row) => (
                    <button class="repo-config-item" disabled={remove.isPending} classList={{ active: current()?.repo === row.repo }} aria-current={current()?.repo === row.repo ? "true" : undefined} onClick={() => { setSelected(row.repo); setDeleting(""); remove.reset() }}>
                      {row.repo}
                      <Show when={row.status}><span class="squire-repo-state" classList={{ running: row.status === "running", done: row.status === "done", error: row.status === "error" }}>{row.status === "running" ? "working" : row.status === "done" ? "done" : "failed"}</span></Show>
                    </button>
                  )}
                </For>
              </nav>
              <section class="repo-config-content">
                <h3>{current()?.repo}</h3>
                <Show when={current()?.status || starting()}>
                  <div class="squire-status" classList={{ working: running() || starting(), done: !starting() && current()?.status === "done", error: !starting() && current()?.status === "error" }} role="status" aria-live="polite" aria-atomic="true">
                    <span class="squire-status-mark" aria-hidden="true">
                      <Show when={running() || starting()} fallback={current()?.status === "done" ? <CheckIcon /> : "!"}><span class="squire-spinner" /></Show>
                    </span>
                    <div>
                      <strong>{starting() ? "Starting Squire" : running() ? saved() ? "Setup saved, finishing up" : "Squire is working" : current()?.status === "done" ? "Squire finished" : "Squire request failed"}</strong>
                      <p>{starting() ? "Sending your request..." : running() ? current()?.activity || "Inspecting repository and preparing setup" : current()?.status === "done" ? updated() ? "Setup command updated and notes saved. Your request is complete." : "Setup and notes saved. Your request is complete." : "See the error below for details."}</p>
                    </div>
                  </div>
                </Show>
                <div class="squire-section-heading">
                  <span class="review-panel-title">setup command</span>
                  <Show when={saved()}><span class="squire-saved-label"><CheckIcon />{updated() ? "updated" : "saved"}</span></Show>
                </div>
                <Show when={current()?.setupCommand.trim()} fallback={<p class="muted">no setup command configured - tmux opens without preparing dependencies</p>}>
                  <pre class="repo-config-code" classList={{ "is-updated": updated() }} tabindex="0"><code>{current()?.setupCommand}</code></pre>
                </Show>
                <Show when={current()?.notes}>
                  <div class="squire-section-heading"><span class="review-panel-title">Squire notes</span><Show when={saved()}><span class="squire-saved-label"><CheckIcon />saved</span></Show></div>
                  <pre class="squire-notes">{current()?.notes}</pre>
                </Show>
                <Show when={current()?.request || starting()}>
                  <div class="squire-last-request"><span class="review-panel-title">{running() || starting() ? "current request" : current()?.status === "done" ? "completed request" : "last request"}</span><p>{starting() ? ask.variables?.text : current()?.request}</p></div>
                </Show>
                <Show when={current()?.error}>
                  <div class="review-error">{current()?.error}</div>
                </Show>
                <form class="squire-form" onSubmit={(event) => {
                  event.preventDefault()
                  const repo = current()?.repo
                  if (repo && request().trim() && !running()) ask.mutate({ repo, text: request() })
                }}>
                  <label class="review-panel-title" for="squire-request">ask Squire</label>
                  <textarea id="squire-request" rows="4" maxlength="12000" placeholder="Inspect this repo and create its setup Bash, including any .env prerequisites..." value={request()} disabled={running() || ask.isPending || remove.isPending} onInput={(event) => {
                    const repo = current()?.repo
                    if (repo) setRequests({ ...requests(), [repo]: event.currentTarget.value })
                  }} />
                  <div class="squire-actions">
                    <button type="submit" disabled={running() || ask.isPending || remove.isPending || !request().trim()}>{running() ? "Squire is inspecting..." : ask.isPending ? "starting..." : "send to Squire"}</button>
                    <Show when={running()}>
                      <button type="button" disabled={cancel.isPending} onClick={() => { const repo = current()?.repo; if (repo) cancel.mutate(repo) }}>cancel</button>
                    </Show>
                  </div>
                  <Show when={ask.error || cancel.error}><div class="review-error">{String(ask.error || cancel.error)}</div></Show>
                </form>
                <p class="muted">Agent-managed Bash, saved immediately. Runs only when preparing a tmux worktree. Each request gets a fresh session, limited to 32 steps and 5 minutes.</p>
                <Show when={deleting() === current()?.repo} fallback={
                  <button type="button" class="topbar-btn danger" disabled={ask.isPending} onClick={() => { remove.reset(); setDeleting(current()?.repo ?? "") }}>delete repo</button>
                }>
                  <div class="squire-form">
                    <p>Delete {deleting()} and its saved setup? Checkout files and review history are kept. Any active Squire request will be cancelled.</p>
                    <div class="squire-actions">
                      <button type="button" class="topbar-btn danger" disabled={remove.isPending} onClick={() => {
                        const repo = deleting()
                        const [owner, name] = repo.split("/")
                        if (!owner || !name) return
                        remove.mutate({ owner, name }, { onSuccess: () => {
                          client.setQueryData<RepoConfig[]>(["repo-config"], (rows) => rows?.filter((row) => row.repo !== repo))
                          setDeleting("")
                        } })
                      }}>{remove.isPending ? "deleting..." : "confirm delete"}</button>
                      <button type="button" disabled={remove.isPending} onClick={() => setDeleting("")}>keep repo</button>
                    </div>
                    <Show when={remove.error}><div class="review-error">{String(remove.error)}</div></Show>
                  </div>
                </Show>
              </section>
            </div>
          </Show>
        </Show>
      </div>
    </div>
  )
}
