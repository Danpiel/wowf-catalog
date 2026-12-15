// The portal's other forms, done through the API without leaving the page: an author's addon texts and logo on the
// account page, and the site owner's moderation buttons on /admin. Without scripts they post as before.
import { APIError, api, part, type PortalUI } from "./data";

// flash shows a line after an element (a form, the moderation page's heading), replacing the one before.
function flash(where: Element, kind: "good" | "bad", text: string): void {
	const holder = where.parentElement;
	if (!holder) return;
	holder.querySelectorAll(":scope > .flash.island").forEach((el) => el.remove());
	const p = document.createElement("p");
	p.className = `flash ${kind} island`;
	p.setAttribute("role", kind === "bad" ? "alert" : "status");
	p.textContent = text;
	where.insertAdjacentElement("afterend", p);
}

async function busy(form: HTMLFormElement, work: () => Promise<void>): Promise<void> {
	const buttons = form.querySelectorAll<HTMLButtonElement>("button");
	buttons.forEach((b) => (b.disabled = true));
	try {
		await work();
	} finally {
		buttons.forEach((b) => (b.disabled = false));
	}
}

const value = (form: HTMLFormElement, name: string) =>
	(form.elements.namedItem(name) as HTMLInputElement | HTMLTextAreaElement | null)?.value ?? "";

// An author's addon: PATCH /api/v1/addons/<name> with the texts, then PUT the logo when one is chosen.
async function saveAddon(ui: PortalUI, form: HTMLFormElement): Promise<void> {
	const name = value(form, "name");
	const fields: Record<string, string> = {};
	for (const key of ["title", "homepage", "license", "description"]) fields[key] = value(form, key);
	await api(ui, "PATCH", "addons/" + part(name), fields);
	const logo = form.elements.namedItem("logo") as HTMLInputElement | null;
	const file = logo?.files?.[0];
	if (logo && file) {
		await api(ui, "PUT", `addons/${part(name)}/logo`, file);
		logo.value = "";
	}
}

// A moderation button: its action through /api/v1/admin, then the page's lists fetched again.
async function moderate(ui: PortalUI, form: HTMLFormElement): Promise<void> {
	const action = value(form, "action");
	const name = part(value(form, "name"));
	switch (action) {
		case "approve":
		case "reject":
		case "hide":
		case "restore":
		case "delete":
			await api(ui, "POST", `admin/addons/${name}/${action}`, { note: value(form, "note") });
			break;
		case "hide_version":
		case "restore_version":
			await api(ui, "POST", `admin/addons/${name}/versions/${part(value(form, "version"))}/${action.split("_")[0]}`);
			break;
		case "block":
		case "unblock":
			await api(ui, "POST", `admin/users/${part(value(form, "user"))}/${action}`);
			break;
		default:
			throw new APIError(400, "unknown action " + action);
	}
}

// refresh puts the page's section, as the server renders it now, in place of the one shown.
async function refresh(): Promise<void> {
	const r = await fetch(location.pathname + location.search, { credentials: "same-origin" });
	if (!r.ok) throw new APIError(r.status, `HTTP ${r.status}`);
	const doc = new DOMParser().parseFromString(await r.text(), "text/html");
	const fresh = doc.querySelector("main section.portal");
	const old = document.querySelector("main section.portal");
	if (fresh && old) old.replaceWith(document.importNode(fresh, true));
}

export function forms(ui: PortalUI): void {
	document.addEventListener("submit", (e) => {
		const form = (e.target as Element).closest?.("form[data-island]") as HTMLFormElement | null;
		if (!form) return;
		const kind = form.dataset.island;
		if (kind === "addon-edit") {
			e.preventDefault();
			busy(form, () => saveAddon(ui, form))
				.then(() => flash(form, "good", ui.texts.saved))
				.catch((err: Error) => flash(form, "bad", err.message));
		} else if (kind === "admin" && ui.page === "admin") {
			e.preventDefault();
			busy(form, () => moderate(ui, form))
				.then(refresh)
				.catch((err: Error) => {
					const head = document.querySelector("main section.portal h1");
					if (head) flash(head, "bad", err.message);
				});
		}
	});
}
