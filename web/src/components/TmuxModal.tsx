import { createEffect, createSignal, For, Show } from "solid-js"
import { copyText, COPIED_MS } from "../clipboard"
import type { TmuxLiveSession, TmuxPick, TmuxWorkflow } from "../types"
import { CheckIcon, ClipboardIcon, CloseIcon } from "./icons"

type Props = {
  picks: TmuxPick[]
  live: TmuxLiveSession | null
  busy: boolean
  error: string
  repo: string
  workflow: TmuxWorkflow | null
  connected: boolean
  onRemove: (file: string) => void
  onConfirm: (skipSetup: boolean) => void
  onClose: () => void
}

export function TmuxModal(props: Props) {
  const [skipSetup, setSkipSetup] = createSignal(false)
  let output: HTMLPreElement | undefined
  const labels = { fetch: "fetch PR", checkout: "checkout files", setup: "prepare dependencies and types", tmux: "create tmux tabs" }
  createEffect(() => {
    props.workflow?.output
    queueMicrotask(() => {
      if (output) output.scrollTop = output.scrollHeight
    })
  })
  return (
    <div class="modal-backdrop" onClick={props.onClose}>
      <div class="modal tmux-modal" onClick={(e) => e.stopPropagation()}>
        <div class="modal-head">
          <span class="review-panel-title">tmux</span>
          <button class="modal-close" title="close" onClick={props.onClose}>
            <CloseIcon />
          </button>
        </div>

        <div class="modal-body">
          <Show when={props.workflow}>
            {(workflow) => (
              <section class="tmux-section">
                <h4 class="tmux-section-title">repo setup · {props.repo}</h4>
                <div role="status" aria-live="polite" class="muted">
                  {workflow().status === "running" ? "setting up your editor - you can close this and keep browsing" : workflow().status === "ready" ? "setup complete" : "setup failed - fix the error and retry"}
                </div>
                <Show when={workflow().status === "running" && !props.connected}>
                  <div class="muted">reconnecting to live updates...</div>
                </Show>
                <div class="tmux-workflow-steps">
                  <For each={workflow().steps}>
                    {(step) => (
                      <div class={`review-stage ${step.status}`}>
                        <span class="review-stage-dot" />
                        <span class="review-stage-name">{labels[step.name]}</span>
                        <span class="muted">{step.status}</span>
                      </div>
                    )}
                  </For>
                </div>
                <pre class="tmux-workflow-output" ref={output} tabindex="0" aria-label="setup command output">{workflow().output.replace(/\u001b\[[0-?]*[ -/]*[@-~]/g, "") || "waiting for setup output..."}</pre>
                <Show when={workflow().error}>
                  <div class="review-error">{workflow().error}</div>
                </Show>
              </section>
            )}
          </Show>
          <Show when={props.error}>
            <div class="review-error">{props.error}</div>
          </Show>

          <Show when={props.live} keyed>
            {(live) => (
              <section class="tmux-section">
                <h4 class="tmux-section-title">
                  session ready
                  <span class="muted"> · {live.windows} window(s)</span>
                </h4>
                <CommandBlock command={live.attach} />
              </section>
            )}
          </Show>

          <section class="tmux-section">
            <h4 class="tmux-section-title">
              {props.live ? "replace with a new selection" : "selected lines"}
            </h4>
            <Show
              when={props.picks.length > 0}
              fallback={<p class="muted">no lines selected - click a line in the diff</p>}
            >
              <ul class="tmux-pick-list">
                <For each={props.picks}>
                  {(pick) => (
                    <li class="tmux-pick-row">
                      <span class="tmux-pick-file">{pick.file}</span>
                      <Show when={pick.line}>
                        <span class="tmux-pick-line">:{pick.line}</span>
                      </Show>
                      <button
                        class="tmux-pick-remove"
                        title="remove"
                        aria-label={`remove ${pick.file}`}
                        onClick={() => props.onRemove(pick.file)}
                      >
                        <CloseIcon />
                      </button>
                    </li>
                  )}
                </For>
              </ul>
            </Show>
          </section>
          <label class="tmux-raw-option">
            <input type="checkbox" checked={skipSetup()} disabled={props.busy} onChange={(event) => setSkipSetup(event.currentTarget.checked)} />
            skip setup - open a raw session without installing dependencies
          </label>
        </div>

        <div class="modal-foot">
          <Show when={props.workflow?.status === "running"}>
            <button class="topbar-btn" onClick={props.onClose}>keep browsing</button>
          </Show>
          <button
            class="review-run"
            disabled={props.picks.length === 0 || props.busy}
            onClick={() => props.onConfirm(skipSetup())}
          >
            {props.busy ? "creating session..." : skipSetup() ? "create raw session" : props.live ? "replace session" : "create session"}
          </button>
        </div>
      </div>
    </div>
  )
}

function CommandBlock(props: { command: string }) {
  const [copied, setCopied] = createSignal(false)

  let timer: ReturnType<typeof setTimeout> | undefined
  const copy = async () => {
    const ok = await copyText(props.command)
    if (!ok) return
    setCopied(true)
    clearTimeout(timer)
    timer = setTimeout(() => setCopied(false), COPIED_MS)
  }

  return (
    <div class="command-block">
      <code>{props.command}</code>
      <button
        class={`command-copy ${copied() ? "copied" : ""}`}
        title="copy"
        aria-label="copy command"
        onClick={copy}
      >
        {copied() ? <CheckIcon /> : <ClipboardIcon />}
      </button>
    </div>
  )
}
