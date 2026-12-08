<script lang="ts">
  let { label }: { label: string } = $props();
</script>

<div class="thinking" role="status"><span class="thinking-dots" aria-hidden="true"><i></i><i></i><i></i></span><span class="sr-only">{label}</span></div>
