// The upload page's island: the zip goes up with a progress bar and the answer shows on the page, without leaving
// it. It asks the API for a one-time upload address (POST /api/v1/slots, with the name and the changes) and PUTs
// the zip there. Without scripts the form posts to /upload as before.
import { render } from "preact";
import { signal, type Signal } from "@preact/signals";
import { answer, api, format, type PortalUI } from "./data";

interface Uploaded {
	addon: string;
	version: string;
	page?: string;
}

type State =
	| { kind: "idle" }
	| { kind: "sending"; pct: number }
	| { kind: "checking" }
	| { kind: "done"; out: Uploaded }
	| { kind: "failed"; error: string };

export function upload(ui: PortalUI): void {
	const form = document.querySelector<HTMLFormElement>('form[data-island="upload"]');
	const box = document.getElementById("upload-result");
	if (!form || !box) return;
	const state = signal<State>({ kind: "idle" });
	let mounted = false;

	form.addEventListener("submit", async (e) => {
		const zip = form.elements.namedItem("zip") as HTMLInputElement | null;
		const file = zip?.files?.[0];
		if (!file) return; // the browser says the zip is required
		e.preventDefault();
		if (state.value.kind === "sending" || state.value.kind === "checking") return;
		if (!mounted) {
			box.textContent = ""; // the answer of a post without scripts
			render(<Result ui={ui} state={state} />, box);
			mounted = true;
		}
		const button = form.querySelector<HTMLButtonElement>("button[type=submit]");
		if (button) button.disabled = true;
		const field = (name: string) => ((form.elements.namedItem(name) as HTMLInputElement | null)?.value || "").trim();
		try {
			state.value = { kind: "sending", pct: 0 };
			const slot = await api<{ upload_url: string }>(ui, "POST", "slots", {
				name: field("name"),
				changelog: field("changelog"),
			});
			const path = new URL(slot.upload_url, location.href).pathname;
			const out = await put(path, file, (pct) => {
				state.value = pct < 100 ? { kind: "sending", pct } : { kind: "checking" };
			});
			state.value = { kind: "done", out };
			form.reset();
		} catch (err) {
			state.value = { kind: "failed", error: (err as Error).message };
		} finally {
			if (button) button.disabled = false;
			box.scrollIntoView({ block: "nearest" });
		}
	});
}

// put sends the zip with XMLHttpRequest, which (unlike fetch) reports the upload's progress.
function put(path: string, file: File, progress: (pct: number) => void): Promise<Uploaded> {
	return new Promise((resolve, reject) => {
		const x = new XMLHttpRequest();
		x.open("PUT", path);
		x.setRequestHeader("Content-Type", "application/zip");
		x.setRequestHeader("Accept", "application/json");
		x.upload.onprogress = (e) => {
			if (e.lengthComputable && e.total > 0) progress(Math.min(99, Math.floor((e.loaded * 100) / e.total)));
		};
		x.upload.onload = () => progress(100);
		x.onload = () => {
			try {
				resolve(answer<Uploaded>(x.status, x.responseText));
			} catch (err) {
				reject(err);
			}
		};
		x.onerror = () => reject(new Error("the upload was cut off"));
		x.send(file);
	});
}

function Result(props: { ui: PortalUI; state: Signal<State> }) {
	const t = props.ui.texts;
	const s = props.state.value;
	switch (s.kind) {
		case "sending":
			return (
				<div class="flash" role="status">
					<p>
						{t.uploading} {s.pct}%
					</p>
					<progress max={100} value={s.pct} />
				</div>
			);
		case "checking":
			return (
				<div class="flash" role="status">
					<p>{t.checking}</p>
					<progress />
				</div>
			);
		case "failed":
			return (
				<p class="flash bad" role="alert">
					{format(t.result_failed, { error: s.error })}
				</p>
			);
		case "done": {
			const { out } = s;
			const key = out.page ? "result_published" : "result_pending";
			return (
				<div class="flash good" role="status">
					<p>{format(t[key], { name: out.addon, version: out.version })}</p>
					{out.page && (
						<p>
							<a class="btn" href={`${props.ui.prefix}/addons/${encodeURIComponent(out.addon)}`}>
								{t.open_page}
							</a>
						</p>
					)}
				</div>
			);
		}
		default:
			return null;
	}
}
