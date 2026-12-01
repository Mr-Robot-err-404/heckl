import { createSignal, For, Show } from "solid-js"
import { resolved, useRepoConfig } from "../queries"
import { CloseIcon } from "./icons"

export function RepoConfigModal(props: { initialRepo: string; onClose: () => void }) {
  const config = useRepoConfig()
  const rows = resolved(config)
  const [selected, setSelected] = createSignal(props.initialRepo)
  const current = () => rows()?.find((row) => row.repo === selected()) ?? rows()?.[0]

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
                    <button class="repo-config-item" classList={{ active: current()?.repo === row.repo }} aria-current={current()?.repo === row.repo ? "true" : undefined} onClick={() => setSelected(row.repo)}>
                      {row.repo}
                    </button>
                  )}
                </For>
              </nav>
              <section class="repo-config-content">
                <h3>{current()?.repo}</h3>
                <span class="review-panel-title">setup command</span>
                <Show when={current()?.setupCommand.trim()} fallback={<p class="muted">no setup command configured - tmux opens without preparing dependencies</p>}>
                  <pre class="repo-config-code" tabindex="0"><code>{current()?.setupCommand}</code></pre>
                </Show>
                <p class="muted">read-only · configured in [tmux.prepare] · changes require a Heckl restart</p>
              </section>
            </div>
          </Show>
        </Show>
      </div>
    </div>
  )
}
