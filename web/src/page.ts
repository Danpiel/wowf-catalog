// What every page does: folded parts open from links, and the language menu remembers the choice.

// A link to a folded part (#changes, #mcp) unfolds it, and so does the page's address ending in one.
export function unfold(): void {
	const open = (id: string) => {
		const el = id && document.getElementById(id);
		if (el instanceof HTMLDetailsElement) el.open = true;
	};
	document.addEventListener("click", (e) => {
		const a = (e.target as Element).closest?.('a[href^="#"]');
		if (a) open(decodeURIComponent((a.getAttribute("href") || "").slice(1)));
	});
	addEventListener("hashchange", () => open(decodeURIComponent(location.hash.slice(1))));
	open(decodeURIComponent(location.hash.slice(1)));
}

// Choosing a language is remembered in a cookie, which the server reads before the browser's Accept-Language (so a
// visitor who picks English is no longer sent to another language).
export function languageCookie(): void {
	document.addEventListener("click", (e) => {
		const a = (e.target as Element).closest?.(".langs a[data-lang]");
		if (!a) return;
		document.cookie = `lang=${a.getAttribute("data-lang")}; Path=/; Max-Age=31536000; SameSite=Lax`;
	});
}
