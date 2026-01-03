<script lang="ts">
	interface Props {
		message: string;
		onRetry?: () => void;
	}

	let { message, onRetry }: Props = $props();
</script>

<div class="flex items-center gap-2 text-red-400 text-xs">
	<span>{message}</span>
	{#if onRetry}
		<button
			onclick={onRetry}
			class="underline hover:text-red-300 transition-colors cursor-pointer"
		>
			Retry
		</button>
	{/if}
</div>
