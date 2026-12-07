import { createEffect, createSignal, For, onCleanup, onMount, Show } from "solid-js";
import { createStore, produce } from "solid-js/store";
import { createQuery, useQueryClient } from "@tanstack/solid-query";
import {
  usePRComments,
  conversationOptions,
  usePRDetail,
  usePrefetch,
  useTmuxSession,
  resolved,
  tmuxSessionKey,
} from "../queries";
import { preloadMarkdownImages } from "../images";
import { createReview, opencodeUrl } from "../review";
import { DiffView } from "./diff/DiffView";
import { diffSides } from "./diff/loadFiles";
import { Markdown } from "./Markdown";
import { Conversation } from "./Conversation";
import { SkeletonLines } from "./Skeleton";
import { ReviewPanel } from "./ReviewPanel";
import { ReviewerComments } from "./ReviewerComments";
import { ConcernModal } from "./ConcernModal";
import { TmuxModal } from "./TmuxModal";
import { useModal } from "../modal";
import { createDiffAnchor, prUrl, type DiffAnchor } from "../github";
import { api, errText } from "../api";
import { dirIcon, fileIcon, iconViewBox, type Icon as FileIcon } from "../fileIcons";
import type {
  ConcernTarget,
  FileTarget,
  RankedConcern,
  ReviewerNote,
  Tab,
  TmuxPick,
  TmuxWorkflow,
} from "../types";

type Props = {
  owner: string;
  repo: string;
  prNumber: number;
  tab: Tab;
  onTabChange: (tab: Tab) => void;
  onBack: () => void;
};

const tabs: Tab[] = ["description", "files", "conversation"];

const Icon = (props: { of: FileIcon }) => (
  <svg class={`nf nf-${props.of[1]}`} viewBox={iconViewBox} aria-hidden="true">
    <path d={props.of[0]} fill="currentColor" />
  </svg>
);

const dirPart = (path: string) => path.slice(0, path.lastIndexOf("/") + 1);
const basePart = (path: string) => path.slice(path.lastIndexOf("/") + 1);

function groupByDir<T>(files: T[], path: (f: T) => string): { dir: string; files: T[] }[] {
  const groups = new Map<string, T[]>();
  for (const f of files) {
    const dir = dirPart(path(f));
    const existing = groups.get(dir);
    if (existing) existing.push(f);
    else groups.set(dir, [f]);
  }
  return [...groups.entries()]
    .sort(([a], [b]) => a.localeCompare(b))
    .map(([dir, files]) => ({ dir, files }));
}

export function PRDetail(props: Props) {
  const detail = usePRDetail(
    () => props.owner,
    () => props.repo,
    () => props.prNumber,
  );
  const detailData = resolved(detail);
  const comments = usePRComments(
    () => props.owner,
    () => props.repo,
    () => props.prNumber,
  );
  const threads = resolved(comments);
  const conversation = createQuery(() => conversationOptions(props.owner, props.repo, props.prNumber));
  const conversationThreads = resolved(conversation);
  const visibleTabs = () => tabs.filter((tab) => tab !== "conversation" || !!conversationThreads()?.length);

  createEffect(() => {
    if (props.tab === "conversation" && conversationThreads()?.length === 0) {
      props.onTabChange("description");
    }
  });

  createEffect(() => {
    preloadMarkdownImages(detailData()?.pr.Body);
    for (const thread of threads() ?? []) {
      for (const note of thread.notes) preloadMarkdownImages(note.body);
    }
  });
  const review = createReview(
    () => props.owner,
    () => props.repo,
    () => props.prNumber,
  );
  const opencodeSessionPath = () =>
    review.review()?.agents.find((agent) => agent.name === "heckl")?.opencodeSessionPath;
  const [filesMounted, setFilesMounted] = createSignal(false);
  const [diffFullscreen, setDiffFullscreen] = createSignal(false);
  const [sideTab, setSideTab] = createSignal<"files" | "review">("files");
  const [openConcern, setOpenConcern] = createSignal<RankedConcern | null>(null);
  const [focus, setFocus] = createSignal<ConcernTarget | null>(null);
  const [fileFocus, setFileFocus] = createSignal<FileTarget | null>(null);
  let fileFocusNonce = 0;
  const prefetch = usePrefetch();
  const queryClient = useQueryClient();

  const [picks, setPicks] = createStore<{ items: TmuxPick[] }>({ items: [] });
  const modal = useModal();
  const [tmuxBusy, setTmuxBusy] = createSignal(false);
  const [tmuxWorkflow, setTmuxWorkflow] = createSignal<TmuxWorkflow | null>(null);
  const [tmuxConnected, setTmuxConnected] = createSignal(false);
  const tmuxPreparing = () => tmuxWorkflow()?.status === "running";
  let completedWorkflow = "";
  let submittedPicks: TmuxPick[] = [];

  createEffect(() => {
    setTmuxWorkflow(null);
    setTmuxConnected(false);
    completedWorkflow = "";
    submittedPicks = [];
    const stop = api.tmux.workflow(props.owner, props.repo, props.prNumber, setTmuxWorkflow, setTmuxConnected);
    onCleanup(stop);
  });

  createEffect(() => {
    const workflow = tmuxWorkflow();
    if (workflow?.status !== "ready" || workflow.id === completedWorkflow) return;
    completedWorkflow = workflow.id;
    setPicks("items", (items) => items.filter((pick) => !submittedPicks.some((submitted) => submitted.file === pick.file && submitted.line === pick.line)));
    submittedPicks = [];
    void queryClient.invalidateQueries({
      queryKey: tmuxSessionKey(props.owner, props.repo, props.prNumber),
    });
  });
  const [tmuxError, setTmuxError] = createSignal("");

  const tmuxSession = useTmuxSession(
    () => props.owner,
    () => props.repo,
    () => props.prNumber,
  );
  const live = () => (tmuxSession.isSuccess ? (tmuxSession.data ?? null) : null);

  const tmuxBadge = () => {
    if (tmuxPreparing()) return { kind: "preparing", count: 0 };
    if (picks.items.length > 0) return { kind: "picked", count: picks.items.length };
    if (live()) return { kind: "live", count: live()!.windows };
    return { kind: "", count: 0 };
  };

  const pickLine = (file: string, line: number, side: "additions" | "deletions") => {
    const pinned = side === "deletions" ? undefined : line;
    const i = picks.items.findIndex((p) => p.file === file);
    setPicks(
      produce((s) => {
        if (i === -1) s.items.push({ file, line: pinned });
        else s.items[i].line = pinned;
      }),
    );
  };

  const removePick = (file: string) => {
    setPicks(
      produce((s) => {
        const i = s.items.findIndex((p) => p.file === file);
        if (i !== -1) s.items.splice(i, 1);
      }),
    );
  };

  const openTmuxModal = () => {
    setTmuxError("");
    modal.open("tmux");
  };

  const confirmTmux = async (skipSetup: boolean) => {
    if (picks.items.length === 0 || tmuxBusy() || tmuxPreparing()) return;
    setTmuxBusy(true);
    setTmuxError("");
    submittedPicks = picks.items.map((p) => ({ ...p }));
    try {
      const result = await api.tmux.open(
        props.owner,
        props.repo,
        props.prNumber,
        submittedPicks,
        skipSetup,
      );
      if ("workflow" in result) {
        setTmuxWorkflow((current) => current?.id === result.workflow.id && current.status !== "running" ? current : result.workflow);
        return;
      }
      setPicks("items", []);
      await queryClient.invalidateQueries({
        queryKey: tmuxSessionKey(props.owner, props.repo, props.prNumber),
      });
    } catch (e) {
      setTmuxError(errText(e));
    } finally {
      setTmuxBusy(false);
    }
  };

  createEffect(() => {
    if (props.tab === "files") setFilesMounted(true);
    else setDiffFullscreen(false);
  });

  onMount(() => {
    const onKeyDown = (event: KeyboardEvent) => {
      if (event.defaultPrevented || event.repeat || event.ctrlKey || event.metaKey || event.altKey) return;
      if (event.target instanceof Element && event.target.closest("input, textarea, select, button, a, [contenteditable], [role='dialog']")) return;
      if (event.key.toLowerCase() === "f" && props.tab === "files") {
        event.preventDefault();
        if (event.target instanceof HTMLElement && event.target.closest(".diffview-host")) event.target.blur();
        setDiffFullscreen((value) => !value);
      } else if (event.key === "Escape" && diffFullscreen()) {
        event.preventDefault();
        setDiffFullscreen(false);
      }
    };
    window.addEventListener("keydown", onKeyDown);
    onCleanup(() => window.removeEventListener("keydown", onKeyDown));
  });

  const focusLine = (file: string, line: number, side: "additions" | "deletions", rank: number) => {
    setFocus({ file, line, side, rank });
    prefetch.diff(props.owner, props.repo, props.prNumber);
    props.onTabChange("files");
  };

  const focusFile = (file: string) => {
    setFileFocus({ file, nonce: fileFocusNonce++ });
    prefetch.diff(props.owner, props.repo, props.prNumber);
    props.onTabChange("files");
  };

  const focusConcern = (concern: RankedConcern) => {
    if (concern.line == null || concern.side == null) {
      focusFile(concern.file);
      return;
    }
    focusLine(concern.file, concern.line, concern.side, concern.rank);
  };

  const focusNote = (note: ReviewerNote) => {
    if (!note.file || note.line == null || note.side == null) return;
    focusLine(note.file, note.line, note.side, 0);
  };

  const anchorTarget = (): DiffAnchor | null => {
    if (props.tab !== "files") return null;

    const f = focus();
    if (f) return { file: f.file, line: f.line, side: f.side };

    const picked = picks.items.filter((p) => p.line != null);
    const pick = picked[picked.length - 1];
    return pick ? { file: pick.file, line: pick.line!, side: "additions" } : null;
  };

  const anchor = createDiffAnchor(anchorTarget);

  const githubUrl = () => {
    const base = prUrl(props.owner, props.repo, props.prNumber);
    if (props.tab !== "files") return base;
    return `${base}/files${anchor() ?? ""}`;
  };

  const prefetchFiles = () => {
    prefetch.diff(props.owner, props.repo, props.prNumber);
  };

  const prefetchConversation = () => {
    prefetch.conversation(props.owner, props.repo, props.prNumber);
  };

  return (
    <div class="pr-detail" classList={{ "diff-fullscreen": diffFullscreen() }}>
      <div class="pr-tabs">
        <div class="pr-tabs-main">
          <For each={visibleTabs()}>
            {(tab) => (
              <button
                class={`pr-tab ${props.tab === tab ? "active" : ""}`}
                onClick={() => props.onTabChange(tab)}
                onMouseEnter={tab === "files" ? prefetchFiles : tab === "conversation" ? prefetchConversation : undefined}
                onFocus={tab === "files" ? prefetchFiles : tab === "conversation" ? prefetchConversation : undefined}
              >
                {tab}
              </button>
            )}
          </For>

          <Show when={detailData()} keyed>
            {(d) => (
              <span class="pr-stats">
                <img
                  class="pr-author-avatar"
                  src={d.pr.AuthorAvatar}
                  alt={d.pr.Author}
                  title={d.pr.Author}
                  loading="lazy"
                />
                <Show when={d.pr.headRef && d.pr.baseRef}>
                  <span
                    class="pr-branches"
                    title={`${d.pr.headRef} -> ${d.pr.baseRef}`}
                    aria-label={`source ${d.pr.headRef}, target ${d.pr.baseRef}`}
                  >
                    <span>{d.pr.headRef}</span>
                    <span class="pr-branch-arrow" aria-hidden="true">
                      -&gt;
                    </span>
                    <span>{d.pr.baseRef}</span>
                  </span>
                </Show>
                <span class="pr-diff-stat">
                  <span class="additions">+{d.files.reduce((n, f) => n + f.Additions, 0)}</span>
                  <span class="deletions">-{d.files.reduce((n, f) => n + f.Deletions, 0)}</span>
                </span>
              </span>
            )}
          </Show>
        </div>

        <div class="pr-tabs-side">
          <a
            class="pr-github-link"
            href={githubUrl()}
            target="_blank"
            rel="noreferrer"
            title="continue in github"
            aria-label="continue in github"
          >
            <span class="brand-mark is-github" />
          </a>

          <Show when={opencodeSessionPath()}>
            <a
              class="pr-github-link"
              href={opencodeUrl(opencodeSessionPath())}
              target="_blank"
              rel="noreferrer"
              title="continue in opencode"
              aria-label="continue in opencode"
            >
              <span class="brand-mark is-opencode" />
            </a>
          </Show>

          <button
            class={`tmux-btn ${tmuxBadge().kind}`}
            title={tmuxPreparing() ? "editor setup in progress" : live() ? "tmux session ready" : "open selected lines in nvim"}
            aria-label={tmuxPreparing() ? "editor setup in progress" : live() ? "tmux session ready" : "open selected lines in nvim"}
            onClick={openTmuxModal}
          >
            <span class="brand-mark is-tmux" />
            <span class="tmux-btn-count" classList={{ "is-empty": !tmuxBadge().count && !tmuxPreparing() }}>
              {tmuxPreparing() ? "..." : tmuxBadge().count || ""}
            </span>
          </button>
        </div>
      </div>

      <div class="review-layout">
        <div class="review-diff pr-tab-content">
          <Show when={props.tab === "description"}>
            <div class="pr-description">
              <div class="pr-description-body">
                <Show when={detailData()} keyed>
                  {(d) => (
                    <Show when={d.pr.Body} fallback={<span class="muted">no description</span>}>
                      <Markdown content={d.pr.Body} />
                    </Show>
                  )}
                </Show>
                <Show when={detail.isPending}>
                  <SkeletonLines />
                </Show>
              </div>
            </div>
          </Show>

          <Show when={props.tab === "conversation"}>
            <Conversation owner={props.owner} repo={props.repo} prNumber={props.prNumber} />
          </Show>

          <Show when={filesMounted()}>
            <div class={`diff-tab-panel ${props.tab === "files" ? "" : "hidden"}`}>
              <DiffView
                owner={props.owner}
                repo={props.repo}
                prNumber={props.prNumber}
                sides={diffSides(detailData()?.pr)}
                focus={focus()}
                fileFocus={fileFocus()}
                threads={threads() ?? []}
                active={props.tab === "files"}
                onPickLine={pickLine}
                onUnpickLine={removePick}
              />
            </div>
          </Show>
        </div>

        <div class="pr-sidebar">
          <div class="pr-sidebar-tabs" aria-label="sidebar views">
            <button
              class="pr-sidebar-tab"
              classList={{ active: sideTab() === "files" }}
              aria-pressed={sideTab() === "files"}
              onClick={() => setSideTab("files")}
            >
              FILES
            </button>
            <button
              class="pr-sidebar-tab"
              classList={{ active: sideTab() === "review" }}
              aria-pressed={sideTab() === "review"}
              onClick={() => setSideTab("review")}
            >
              REVIEWS
            </button>
          </div>
          <aside class="review-rail" classList={{ "desc-rail": sideTab() === "files" }}>
            <Show when={sideTab() === "files"}>
              <Show when={detailData()} keyed>
                {(d) => (
                  <div class="desc-files">
                    <For each={groupByDir(d.files, (f) => f.Filename)}>
                      {(group) => {
                        const statWidth =
                          Math.max(...group.files.map((f) => `+${f.Additions}`.length)) +
                          Math.max(...group.files.map((f) => `-${f.Deletions}`.length));
                        return (
                          <div class="desc-group">
                            <div class="desc-group-dir" title={group.dir || "/"}>
                              <Icon of={dirIcon(group.dir)} />
                              <span class="desc-group-path">{group.dir || "./"}</span>
                            </div>
                            <For each={group.files}>
                              {(f) => (
                                <button
                                  class="desc-file-row"
                                  onClick={() => focusFile(f.Filename)}
                                  onMouseEnter={prefetchFiles}
                                  title={f.Filename}
                                >
                                  <Icon of={fileIcon(f.Filename)} />
                                  <span class="desc-file-name">{basePart(f.Filename)}</span>
                                  <span
                                    class="desc-file-stat"
                                    style={{ width: `calc(${statWidth}ch + 6px)` }}
                                  >
                                    <span class="additions">+{f.Additions}</span>
                                    <span class="deletions">-{f.Deletions}</span>
                                  </span>
                                </button>
                              )}
                            </For>
                          </div>
                        );
                      }}
                    </For>
                  </div>
                )}
              </Show>
              <Show when={detail.isPending}>
                <div class="desc-files-pending">
                  <SkeletonLines />
                </div>
              </Show>
            </Show>
            <Show when={sideTab() === "review"}>
              <ReviewPanel
                state={review}
                activeRank={focus()?.rank}
                onFocusConcern={focusConcern}
                onOpenConcern={setOpenConcern}
              />
              <ReviewerComments
                threads={threads() ?? []}
                onFocusNote={focusNote}
              />
            </Show>
          </aside>
        </div>
      </div>

      <Show when={modal.isOpen("tmux")}>
        <TmuxModal
          picks={picks.items}
          live={live()}
          busy={tmuxBusy() || tmuxPreparing()}
          workflow={tmuxWorkflow()}
          connected={tmuxConnected()}
          repo={`${props.owner}/${props.repo} #${props.prNumber}`}
          error={tmuxError()}
          onRemove={removePick}
          onConfirm={confirmTmux}
          onClose={modal.close}
        />
      </Show>
      <Show when={openConcern()} keyed>
        {(concern) => (
          <ConcernModal
            concern={concern}
            onFocus={() => {
              setOpenConcern(null);
              focusConcern(concern);
            }}
            onClose={() => setOpenConcern(null)}
          />
        )}
      </Show>
    </div>
  );
}
