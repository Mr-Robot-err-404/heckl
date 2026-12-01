import { createEffect, createSignal, For, onMount, Show } from "solid-js";
import { useNavigate, useParams } from "@tanstack/solid-router";
import { errText } from "../api";
import {
  useAddRepo,
  useOrgs,
  useRepos,
  usePRs,
  usePRDetail,
  useNotifications,
  usePrefetch,
  resolved,
} from "../queries";
import { useActiveReviews } from "../activeReviews";
import { AgentConfigModal } from "./AgentConfigModal";
import { BellIcon, BotIcon, PaletteIcon, RepoConfigIcon, TmuxIcon } from "./icons";
import { RepoConfigModal } from "./RepoConfigModal";
import { NotificationsModal } from "./NotificationsModal";
import { ThemeModal } from "./ThemeModal";
import { TmuxSessionsModal } from "./TmuxSessionsModal";
import { useModal } from "../modal";

export function TopBar() {
  const activeReviews = useActiveReviews();
  const orgs = useOrgs();
  const repos = useRepos();
  const addRepo = useAddRepo();
  const prefetch = usePrefetch();
  const navigate = useNavigate();
  const [input, setInput] = createSignal("");
  const [error, setError] = createSignal<string | null>(null);
  const [adding, setAdding] = createSignal(false);
  const modal = useModal();
  const notifications = useNotifications();
  const unread = () => (notifications.isSuccess ? (notifications.data?.length ?? 0) : 0);

  onMount(() => prefetch.agentConfig());

  const params = useParams({ strict: false });
  const selectedKey = () => {
    const p = params();
    return p.owner && p.repo ? `${p.owner}/${p.repo}` : "";
  };
  const prNumber = () => {
    const n = parseInt(params().pr ?? "", 10);
    return isNaN(n) ? null : n;
  };

  const prDetail = usePRDetail(
    () => params().owner ?? "",
    () => params().repo ?? "",
    () => prNumber(),
  );
  const prs = usePRs(
    () => prNumber() == null ? (params().owner ?? "") : "",
    () => prNumber() == null ? (params().repo ?? "") : "",
  );

  let selectRef: HTMLSelectElement | undefined;

  const orgData = resolved(orgs);
  const repoData = resolved(repos);
  const detailData = resolved(prDetail);
  const prData = resolved(prs);

  const reposByOrg = () => {
    const orgList = orgData() ?? [];
    const repoList = repoData() ?? [];
    return orgList.map((org) => ({
      org,
      repos: repoList.filter((r) => r.Owner === org),
    }));
  };

  const orphan = () => {
    const key = selectedKey();
    if (!key) return null;
    const known = (repoData() ?? []).some((r) => `${r.Owner}/${r.Name}` === key);
    return known ? null : key;
  };

  createEffect(() => {
    const key = selectedKey();
    reposByOrg();
    orphan();
    if (selectRef) selectRef.value = key;
  });

  function handleRepoChange(e: Event) {
    const val = (e.target as HTMLSelectElement).value;
    if (val === "__add__") {
      setAdding(true);
      return;
    }
    const [owner, repo] = val.split("/");
    navigate({ to: "/$owner/$repo", params: { owner, repo } });
  }

  function handleAdd() {
    const parts = input().trim().split("/");
    if (parts.length !== 2 || !parts[0] || !parts[1]) {
      setError("owner/repo");
      return;
    }
    addRepo.mutate(
      { owner: parts[0], name: parts[1] },
      {
        onSuccess: (repo) => {
          setInput("");
          setError(null);
          setAdding(false);
          navigate({ to: "/$owner/$repo", params: { owner: repo.Owner, repo: repo.Name } });
        },
        onError: (e) => setError(errText(e)),
      },
    );
  }

  return (
    <header class="topbar">
      <div class="topbar-left">
        <button
          class="topbar-brand"
          onMouseEnter={() => prefetch.historyPage(0)}
          onClick={() => navigate({ to: "/", search: { page: 0 } })}
        >
          heckl
          <Show when={activeReviews.count() > 0}>
            <span class="brand-badge">{activeReviews.count()}</span>
          </Show>
        </button>
        <Show
          when={!adding()}
          fallback={
            <div class="repo-input-wrap">
              <input
                class="repo-input"
                placeholder="owner/repo"
                value={input()}
                autofocus
                onInput={(e) => setInput(e.currentTarget.value)}
                onKeyDown={(e) => {
                  if (e.key === "Enter") handleAdd();
                  if (e.key === "Escape") {
                    setAdding(false);
                    setInput("");
                    setError(null);
                  }
                }}
              />
              <button class="topbar-btn" onClick={handleAdd}>
                add
              </button>
              <button
                class="topbar-btn"
                onClick={() => {
                  setAdding(false);
                  setInput("");
                  setError(null);
                }}
              >
                cancel
              </button>
              <Show when={error()}>
                <span class="input-error">{error()}</span>
              </Show>
            </div>
          }
        >
          <select
            ref={selectRef}
            class="repo-select"
            value={selectedKey()}
            onChange={handleRepoChange}
          >
            <option value="" disabled>
              select repo
            </option>
            <Show when={orphan()}>{(key) => <option value={key()}>{key()}</option>}</Show>
            <For each={reposByOrg()}>
              {(group) => (
                <optgroup label={group.org}>
                  <For each={group.repos}>
                    {(repo) => (
                      <option
                        value={`${repo.Owner}/${repo.Name}`}
                        onMouseEnter={() => {
                          prefetch.prs(repo.Owner, repo.Name);
                          prefetch.repoHistory(repo.Owner, repo.Name, 0);
                        }}
                      >
                        {repo.Name}
                      </option>
                    )}
                  </For>
                </optgroup>
              )}
            </For>
            <option value="__add__">+ add repo</option>
          </select>
        </Show>
        <Show when={!adding() && selectedKey()}>
          <button
            class="topbar-brand topbar-prlist"
            title="back to the pr list"
            disabled={prNumber() == null}
            onMouseEnter={() => prefetch.prs(params().owner!, params().repo!)}
            onClick={() =>
              navigate({
                to: "/$owner/$repo",
                params: { owner: params().owner!, repo: params().repo! },
              })
            }
          >
            pr list
          </button>
        </Show>
      </div>
      <Show when={detailData()} keyed>
        {(d) => <span class="topbar-pr-title">{d.pr.Title}</span>}
      </Show>
      <Show when={prNumber() == null && selectedKey() && prData()} keyed>
        {(list) => <span class="topbar-pr-title">{list.length} open pull requests</span>}
      </Show>
      <div class="topbar-right">
        <button
          class="topbar-btn topbar-config"
          title="repo config"
          aria-label="repo config"
          onMouseEnter={() => prefetch.repoConfig()}
          onClick={() => modal.open("repo-config")}
        >
          <RepoConfigIcon />
        </button>
        <button
          class="topbar-btn topbar-config"
          title="tmux sessions"
          aria-label="tmux sessions"
          onMouseEnter={() => prefetch.tmux()}
          onClick={() => modal.open("tmux-sessions")}
        >
          <TmuxIcon />
        </button>
        <button
          class="topbar-btn topbar-config topbar-bell"
          title="notifications"
          aria-label="notifications"
          onClick={() => modal.open("notifications")}
        >
          <BellIcon />
          <Show when={unread() > 0}>
            <span class="bell-badge">{unread()}</span>
          </Show>
        </button>
        <button class="topbar-btn topbar-config" title="theme" onClick={() => modal.open("theme")}>
          <PaletteIcon />
        </button>
        <button
          class="topbar-btn topbar-config"
          title="agent config"
          onClick={() => modal.open("agents")}
        >
          <BotIcon />
        </button>
      </div>
      <Show when={modal.isOpen("agents")}>
        <AgentConfigModal onClose={modal.close} />
      </Show>
      <Show when={modal.isOpen("repo-config")}>
        <RepoConfigModal initialRepo={selectedKey()} onClose={modal.close} />
      </Show>
      <Show when={modal.isOpen("notifications")}>
        <NotificationsModal onClose={modal.close} />
      </Show>
      <Show when={modal.isOpen("theme")}>
        <ThemeModal onClose={modal.close} />
      </Show>
      <Show when={modal.isOpen("tmux-sessions")}>
        <TmuxSessionsModal onClose={modal.close} />
      </Show>
    </header>
  );
}
