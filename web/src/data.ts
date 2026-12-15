// What the server gives the islands, and the small helpers they share.

// island reads the data the server put in the page as <script type="application/json" id="…">.
export function island<T>(id: string): T | null {
	const el = document.getElementById(id);
	if (!el) return null;
	try {
		return JSON.parse(el.textContent || "") as T;
	} catch {
		return null;
	}
}

// format fills a text's {name} places, as the server's texts do.
export function format(text: string, vars: Record<string, string | number> = {}): string {
	return text.replace(/\{(\w+)\}/g, (all, key: string) => (key in vars ? String(vars[key]) : all));
}

// PortalUI is the portal pages' data (the portal-ui island): the language, the CSRF token for the API, the texts.
export interface PortalUI {
	page: "account" | "upload" | "admin";
	lang: string;
	prefix: string;
	csrf: string;
	texts: Record<string, string>;
	date: string;
	months: string[];
	tokens?: Token[] | null;
}

export interface Token {
	id: number;
	name: string;
	hint: string;
	created: string;
	last_used: string | null;
}

// dateText writes an ISO date the way the server's pages do ("4 May 2026").
export function dateText(ui: PortalUI, iso: string | null | undefined): string {
	if (!iso || iso.length < 10) return "";
	const m = Number(iso.slice(5, 7));
	const d = Number(iso.slice(8, 10));
	if (!Number.isInteger(m) || !Number.isInteger(d) || m < 1 || m > ui.months.length) return "";
	return format(ui.date, { d, m: ui.months[m - 1], y: iso.slice(0, 4) });
}

// APIError is a refused API call: its status and the server's reason.
export class APIError extends Error {
	constructor(
		readonly status: number,
		message: string,
	) {
		super(message);
	}
}

// answer is an API answer's JSON, or the APIError it carries.
export function answer<T>(status: number, text: string): T {
	let data: any = null;
	try {
		data = JSON.parse(text);
	} catch {
		// not JSON: a proxy's page, a dropped connection
	}
	if (status < 200 || status >= 300 || data === null || typeof data !== "object") {
		const reason = (data && typeof data.error === "string" && data.error) || text.trim().slice(0, 300);
		throw new APIError(status, reason || `HTTP ${status}`);
	}
	return data as T;
}

// api calls /api/v1 with the session cookie: writes carry the page's CSRF token, as the server asks.
export async function api<T = any>(ui: PortalUI, method: string, path: string, body?: unknown): Promise<T> {
	const headers: Record<string, string> = { Accept: "application/json", "X-CSRF-Token": ui.csrf };
	let payload: BodyInit | undefined;
	if (body instanceof Blob) {
		payload = body;
		headers["Content-Type"] = body.type || "application/octet-stream";
	} else if (body !== undefined) {
		payload = JSON.stringify(body);
		headers["Content-Type"] = "application/json";
	}
	let r: Response;
	try {
		r = await fetch("/api/v1/" + path, { method, headers, body: payload, credentials: "same-origin" });
	} catch {
		throw new APIError(0, "no connection to the server");
	}
	return answer<T>(r.status, await r.text());
}

// part is one piece of an API path (an addon's name, a version), escaped.
export const part = encodeURIComponent;
