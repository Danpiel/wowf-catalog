// The index page's island: search, game and kind filters and the order of the cards, kept in the address
// (?q=&game=&kind=&sort=) so a filtered list can be linked. The server renders every card; without scripts the
// page is the whole catalog, and the search box is the only part that needs this island.
import { render } from "preact";
import { batch, effect, signal, type Signal } from "@preact/signals";
import { island } from "./data";

interface CatalogUI {
	lang: string;
	filter: string;
	nothing: string;
	games: Record<string, string>;
	all: string;
	addons: string;
	libraries: string;
	game: string;
	any_game: string;
	sort_name: string;
	sort_new: string;
}

interface Card {
	el: HTMLElement;
	grid: HTMLElement;
	index: number;
	kind: string;
	flavors: string[];
	released: string;
	search: string;
}

type Sort = "name" | "new";

const kinds = ["addon", "library"];

export function catalog(): void {
	const input = document.getElementById("filter") as HTMLInputElement | null;
	const tools = document.getElementById("catalog-tools");
	const ui = island<CatalogUI>("catalog-ui");
	if (!input || !tools || !ui) return;

	const cards: Card[] = Array.from(document.querySelectorAll<HTMLElement>(".card")).map((el, index) => ({
		el,
		grid: el.parentElement as HTMLElement,
		index,
		kind: el.dataset.kind || "addon",
		flavors: (el.dataset.flavors || "").split(" ").filter(Boolean),
		released: el.dataset.released || "",
		search: el.dataset.search || "",
	}));
	const grids = Array.from(new Set(cards.map((c) => c.grid)));
	const groups = Array.from(document.querySelectorAll<HTMLElement>(".group"));
	const nothing = document.querySelector<HTMLElement>(".nothing");

	const params = new URLSearchParams(location.search);
	const pick = (value: string | null, allowed: string[]) => (value && allowed.includes(value) ? value : "");
	const q = signal(params.get("q") || "");
	const game = signal(pick(params.get("game"), Object.keys(ui.games)));
	const kind = signal(pick(params.get("kind"), kinds));
	const sort = signal<Sort>(params.get("sort") === "new" ? "new" : "name");
	input.value = q.value;
	input.addEventListener("input", () => (q.value = input.value));

	// which cards show
	effect(() => {
		const words = q.value.toLowerCase().split(/\s+/).filter(Boolean);
		const g = game.value;
		const k = kind.value;
		let shown = 0;
		for (const c of cards) {
			const show =
				words.every((w) => c.search.includes(w)) && (!g || c.flavors.includes(g)) && (!k || c.kind === k);
			c.el.hidden = !show;
			if (show) shown++;
		}
		for (const group of groups) group.hidden = !group.querySelector(".card:not([hidden])");
		if (nothing) nothing.hidden = shown > 0;
	});

	// their order: the server's (by name), or the newest release first
	effect(() => {
		const newest = sort.value === "new";
		for (const grid of grids) {
			const list = cards.filter((c) => c.grid === grid);
			list.sort((a, b) =>
				newest && a.released !== b.released ? (a.released < b.released ? 1 : -1) : a.index - b.index,
			);
			for (const c of list) grid.appendChild(c.el);
		}
	});

	// the address
	effect(() => {
		const p = new URLSearchParams(location.search);
		const set = (key: string, value: string) => (value ? p.set(key, value) : p.delete(key));
		set("q", q.value.trim());
		set("game", game.value);
		set("kind", kind.value);
		set("sort", sort.value === "new" ? "new" : "");
		const query = p.toString();
		const url = location.pathname + (query ? "?" + query : "") + location.hash;
		if (url !== location.pathname + location.search + location.hash) history.replaceState(history.state, "", url);
	});

	// the browser's back and forward between filtered lists
	addEventListener("popstate", () => {
		const p = new URLSearchParams(location.search);
		batch(() => {
			q.value = p.get("q") || "";
			game.value = pick(p.get("game"), Object.keys(ui.games));
			kind.value = pick(p.get("kind"), kinds);
			sort.value = p.get("sort") === "new" ? "new" : "name";
		});
		input.value = q.value;
	});

	tools.hidden = false;
	render(<Tools ui={ui} game={game} kind={kind} sort={sort} />, tools);
}

function Tools(props: { ui: CatalogUI; game: Signal<string>; kind: Signal<string>; sort: Signal<Sort> }) {
	const { ui } = props;
	return (
		<>
			<Chips
				label={ui.game}
				value={props.game}
				options={[["", ui.any_game], ...Object.entries(ui.games)] as [string, string][]}
			/>
			<Chips
				label={ui.all}
				value={props.kind}
				options={[
					["", ui.all],
					["addon", ui.addons],
					["library", ui.libraries],
				]}
			/>
			<select
				class="sort"
				aria-label={ui.sort_name + " / " + ui.sort_new}
				value={props.sort.value}
				onChange={(e) => (props.sort.value = (e.currentTarget as HTMLSelectElement).value as Sort)}
			>
				<option value="name">{ui.sort_name}</option>
				<option value="new">{ui.sort_new}</option>
			</select>
		</>
	);
}

function Chips(props: { label: string; value: Signal<string>; options: [string, string][] }) {
	return (
		<div class="chips" role="group" aria-label={props.label}>
			{props.options.map(([value, text]) => (
				<button
					type="button"
					class="chip"
					aria-pressed={props.value.value === value ? "true" : "false"}
					onClick={() => (props.value.value = value)}
				>
					{text}
				</button>
			))}
		</div>
	);
}
