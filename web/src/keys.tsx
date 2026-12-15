// The account page's API keys: created and revoked through the API, the list kept on the page. A new key is shown
// once, with a button that copies it. Without scripts the forms post to /account/token as before.
import { render } from "preact";
import { useSignal } from "@preact/signals";
import { api, dateText, format, type PortalUI, type Token } from "./data";

export function keys(ui: PortalUI): void {
	const box = document.getElementById("keys-island");
	if (!box || ui.page !== "account") return;
	// a key the server has just shown (a post without scripts) stays on the page
	const shown = box.querySelector("pre.token code")?.textContent || "";
	box.textContent = "";
	render(<Keys ui={ui} shown={shown} />, box);
}

function Keys(props: { ui: PortalUI; shown: string }) {
	const { ui } = props;
	const t = ui.texts;
	const tokens = useSignal<Token[]>(ui.tokens || []);
	const fresh = useSignal(props.shown);
	const copied = useSignal(false);
	const error = useSignal("");
	const busy = useSignal(false);
	const name = useSignal("");

	async function run(work: () => Promise<void>) {
		busy.value = true;
		error.value = "";
		try {
			await work();
		} catch (err) {
			error.value = (err as Error).message;
		} finally {
			busy.value = false;
		}
	}

	const create = (e: Event) => {
		e.preventDefault();
		run(async () => {
			const made = await api<{ token: string }>(ui, "POST", "tokens", { name: name.value.trim() || "API key" });
			fresh.value = made.token;
			copied.value = false;
			name.value = "";
			tokens.value = (await api<{ tokens: Token[] | null }>(ui, "GET", "tokens")).tokens || [];
		});
	};

	const revoke = (key: Token) =>
		run(async () => {
			await api(ui, "DELETE", "tokens/" + key.id);
			tokens.value = tokens.value.filter((k) => k.id !== key.id);
		});

	const copy = async () => {
		try {
			await navigator.clipboard.writeText(fresh.value);
			copied.value = true;
		} catch {
			// no clipboard here (an http page, a refusal): the key stays selectable
		}
	};

	return (
		<>
			{fresh.value && (
				<div class="flash good">
					<p>{t.token_new}</p>
					<pre class="token">
						<code>{fresh.value}</code>
					</pre>
					{navigator.clipboard && (
						<p>
							<button class="btn small" type="button" onClick={copy}>
								{copied.value ? t.copied : t.copy}
							</button>
						</p>
					)}
				</div>
			)}
			{error.value && (
				<p class="flash bad" role="alert">
					{error.value}
				</p>
			)}
			{tokens.value.length > 0 ? (
				<table class="keys">
					<tbody>
						{tokens.value.map((k) => (
							<tr key={k.id}>
								<td>
									<strong>{k.name}</strong>
								</td>
								<td>
									<code>{k.hint}</code>
								</td>
								<td class="muted small">
									{dateText(ui, k.created)} ·{" "}
									{k.last_used ? format(t.token_used, { date: dateText(ui, k.last_used) }) : t.token_never}
								</td>
								<td>
									<button class="btn ghost small" type="button" disabled={busy.value} onClick={() => revoke(k)}>
										{t.token_revoke}
									</button>
								</td>
							</tr>
						))}
					</tbody>
				</table>
			) : (
				<p class="muted">{t.token_none}</p>
			)}
			<form class="inline" onSubmit={create}>
				<label class="sr" for="key-name">
					{t.token_name}
				</label>
				<input
					id="key-name"
					name="name"
					maxLength={60}
					placeholder={t.token_name}
					value={name.value}
					onInput={(e) => (name.value = (e.currentTarget as HTMLInputElement).value)}
				/>
				<button class="btn" type="submit" disabled={busy.value}>
					{t.token_create}
				</button>
			</form>
		</>
	);
}
