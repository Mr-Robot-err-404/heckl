import { createQuery } from "@tanstack/solid-query"
import { For, Show } from "solid-js"
import { errText } from "../api"
import { relativeTime } from "../review"
import { conversationOptions, resolved } from "../queries"
import { Markdown } from "./Markdown"
import { SkeletonLines } from "./Skeleton"

export function Conversation(props: { owner: string; repo: string; prNumber: number }) {
  const conversation = createQuery(() => conversationOptions(props.owner, props.repo, props.prNumber))
  const threads = resolved(conversation)

  return (
    <div class="pr-description">
      <div class="pr-description-body conversation">
        <Show when={conversation.isPending}><SkeletonLines /></Show>
        <Show when={conversation.isError}>
          <p role="alert">{errText(conversation.error)}</p>
          <button onClick={() => void conversation.refetch()}>retry</button>
        </Show>
        <Show when={threads()?.length === 0}>
          <span class="muted">no conversation yet</span>
        </Show>
        <For each={threads()}>
          {(thread) => (
            <section class="conversation-thread">
              <div class="conversation-context">
                <Show when={thread.kind === "file"} fallback={thread.kind === "review" ? "review" : "PR comment"}>
                  <span>{thread.comments[0].path}</span>
                  <Show when={thread.comments[0].line ?? thread.comments[0].original_line}>
                    {(line) => <span>:{line()}</span>}
                  </Show>
                  <Show when={thread.comments[0].line == null}><span> · outdated</span></Show>
                </Show>
              </div>
              <For each={thread.comments}>
                {(comment, index) => (
                  <article class="conversation-comment" classList={{ "is-reply": index() > 0 }}>
                    <div class="conversation-comment-head">
                      <img class="reviewer-avatar" src={comment.user.avatar_url} alt="" loading="lazy" />
                      <strong>{comment.user.login}</strong>
                      <Show when={index() > 0}><span class="muted">reply</span></Show>
                      <Show when={comment.state}><span class="muted">{comment.state?.toLowerCase().replace(/_/g, " ")}</span></Show>
                      <a href={comment.html_url} target="_blank" rel="noreferrer" title={comment.created_at}>
                        {relativeTime(comment.created_at)} ↗
                      </a>
                    </div>
                    <Markdown content={comment.body} />
                  </article>
                )}
              </For>
            </section>
          )}
        </For>
      </div>
    </div>
  )
}
