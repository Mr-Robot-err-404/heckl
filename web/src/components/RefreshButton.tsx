type Props = {
  refreshing: boolean
  onRefresh: () => void
}

export function RefreshButton(props: Props) {
  return (
    <button
      class="topbar-btn icon-btn"
      title="refresh pull requests"
      aria-label="refresh pull requests"
      disabled={props.refreshing}
      onClick={() => props.onRefresh()}
    >
      <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.5" aria-hidden="true">
        <path d="M20 7v5h-5M4 17v-5h5" />
        <path d="M6.1 7a7 7 0 0 1 11.5-1L20 9M4 15l2.4 3A7 7 0 0 0 17.9 17" />
      </svg>
    </button>
  )
}
