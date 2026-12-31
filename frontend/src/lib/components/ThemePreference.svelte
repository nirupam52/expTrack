<script lang="ts">
	import { onMount } from 'svelte';

	const options = ['System', 'Light', 'Dark'] as const;
	let theme = $state<(typeof options)[number]>('System');

	onMount(() => {
		const saved = document.documentElement.dataset.theme;
		theme = saved === 'light' ? 'Light' : saved === 'dark' ? 'Dark' : 'System';
	});

	function choose(value: typeof theme) {
		theme = value;
		const preference = value.toLowerCase();
		document.documentElement.dataset.theme = preference;
		try {
			localStorage.setItem('exptrack-theme', preference);
		} catch {
			// The preference still applies in this tab when storage is blocked.
		}
	}
</script>

<section aria-labelledby="theme-title">
	<h2 id="theme-title">Theme</h2>
	<p>Saved on this device.</p>
	<div role="group" aria-labelledby="theme-title">
		{#each options as option (option)}
			<button type="button" aria-pressed={theme === option} onclick={() => choose(option)}>{option}</button>
		{/each}
	</div>
</section>

<style>
	section { background: var(--color-surface); border: 1px solid var(--color-border); border-radius: .9rem; padding: 1rem; }
	p { color: var(--color-muted); margin-bottom: .65rem; }
	div { background: var(--color-background); border-radius: 1.5rem; display: grid; grid-template-columns: repeat(3, 1fr); padding: .2rem; }
	button { background: transparent; border: 0; border-radius: 1.5rem; color: var(--color-text); cursor: pointer; min-height: 44px; }
	button[aria-pressed='true'] { background: var(--color-surface-raised); font-weight: 800; }
</style>
