<script lang="ts">
	interface Props {
		cursor: string;
		onNext: () => void;
		onPrev?: () => void;
		hasPrev?: boolean;
	}

	let { cursor, onNext, onPrev, hasPrev = false }: Props = $props();

	const hasNext = $derived(cursor && cursor.length > 0);
</script>

<div class="flex items-center gap-2 text-xs">
	{#if hasPrev && onPrev}
		<button
			onclick={onPrev}
			class="px-2 py-1 rounded bg-zinc-800 hover:bg-zinc-700 border border-zinc-700 transition-colors cursor-pointer"
		>
			Prev
		</button>
	{/if}
	{#if hasNext}
		<button
			onclick={onNext}
			class="px-2 py-1 rounded bg-zinc-800 hover:bg-zinc-700 border border-zinc-700 transition-colors cursor-pointer"
		>
			Next
		</button>
	{/if}
</div>
