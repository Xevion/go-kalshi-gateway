<script lang="ts">
	interface Props {
		status: string;
		size?: 'sm' | 'md';
	}

	let { status, size = 'sm' }: Props = $props();

	const statusColors: Record<string, string> = {
		open: 'bg-emerald-900/50 text-emerald-400 border-emerald-700/50',
		active: 'bg-emerald-900/50 text-emerald-400 border-emerald-700/50',
		closed: 'bg-zinc-800 text-zinc-400 border-zinc-700',
		settled: 'bg-blue-900/50 text-blue-400 border-blue-700/50',
		finalized: 'bg-blue-900/50 text-blue-400 border-blue-700/50'
	};

	const sizeClasses = {
		sm: 'px-1.5 py-0.5 text-[10px]',
		md: 'px-2 py-0.5 text-xs'
	};

	const colorClass = $derived(
		statusColors[status.toLowerCase()] ?? 'bg-zinc-800 text-zinc-400 border-zinc-700'
	);
</script>

<span class="rounded border font-medium uppercase tracking-wide {colorClass} {sizeClasses[size]}">
	{status}
</span>
