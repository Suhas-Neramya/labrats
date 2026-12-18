<script lang="ts" module>
  const paths = {
    sidebar: '<rect x="3" y="4" width="18" height="16" rx="3" /><path d="M9 4v16" />',
    sidebarOpen: '<rect x="3" y="4" width="18" height="16" rx="3" /><path d="M9 4v16m4-11 3 3-3 3" />',
    sidebarClose: '<rect x="3" y="4" width="18" height="16" rx="3" /><path d="M9 4v16m7-11-3 3 3 3" />',
    close: '<path d="m6 6 12 12M18 6 6 18" />',
    remove: '<path d="m7 7 10 10M17 7 7 17" />',
    compose: '<path d="m14 5 5 5M5 19l4-1L20 7a2.1 2.1 0 0 0-3-3L6 15l-1 4Z" />',
    lock: '<rect x="5" y="10" width="14" height="11" rx="2" /><path d="M8 10V7a4 4 0 0 1 8 0v3m-4 5v2" />',
    globe: '<circle cx="12" cy="12" r="9" /><ellipse cx="12" cy="12" rx="4" ry="9" /><path d="M3 12h18" />',
    menu: '<path d="M4 6h16M4 12h16M4 18h16" />',
    moon: '<path d="M20.5 13.2A8.5 8.5 0 0 1 10.8 3.5a8.5 8.5 0 1 0 9.7 9.7Z" />',
    sun: '<circle cx="12" cy="12" r="4" /><path d="M12 2v2m0 16v2M2 12h2m16 0h2M5 5l1.5 1.5m11 11L19 19M5 19l1.5-1.5m11-11L19 5" />',
    document: '<path d="M8 3h8l4 4v14H4V3h4Zm6 0v6h6M8 13h8M8 17h5" />',
    search: '<circle cx="11" cy="10" r="6" /><path d="m16 15 5 5M8 10h6M11 7v6" />',
    graduation: '<path d="m3 9 9-5 9 5-9 5-9-5Zm4 3v5c3 3 7 3 10 0v-5M21 9v8" />',
    certificate: '<rect x="3" y="4" width="18" height="13" rx="2" /><path d="M7 9h10M7 12h6m1 5 1 4 2-1.5 2 1.5 1-4" />',
    pin: '<path d="M12 21s7-6 7-11a7 7 0 0 0-14 0c0 5 7 11 7 11Z" /><circle cx="12" cy="10" r="2.5" />',
    send: '<path d="m5 12 7-7 7 7M12 5v15" />',
  } as const;
  export type IconName = keyof typeof paths;
</script>

<script lang="ts">
  let { name, class: className }: { name: IconName; class?: string } = $props();
</script>

<!-- Paths are constants above; nothing user-supplied is rendered. -->
<svg class={className} viewBox="0 0 24 24" aria-hidden="true">{@html paths[name]}</svg>
