<script lang="ts">
  import { onMount } from 'svelte';
  import ChatTemplate from './components/templates/ChatTemplate.svelte';
  import { ChatSession } from './lib/chat/session.svelte';
  import { renderer } from './lib/content/renderer.svelte';
  import { preferences } from './lib/preferences/preferences.svelte';

  const session = new ChatSession();
  onMount(() => {
    const stopPreferences = preferences.start();
    const stopSession = session.start();
    renderer.prefetch();
    return () => { stopPreferences(); stopSession(); };
  });
</script>

<svelte:head><title>Gov AI · Examination results</title><meta name="description" content="Chat with Gov AI about Sri Lankan examination results." /></svelte:head>

<ChatTemplate {session} />
