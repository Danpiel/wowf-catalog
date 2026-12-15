// The site's script: plain pages rendered by the server, with Preact islands where a page has something to do.
// Every island starts from what the server rendered, so the pages read and work without it.
import { catalog } from "./catalog";
import { island, type PortalUI } from "./data";
import { forms } from "./forms";
import { keys } from "./keys";
import { languageCookie, unfold } from "./page";
import { upload } from "./upload";

unfold();
languageCookie();
catalog();

const ui = island<PortalUI>("portal-ui");
if (ui) {
	upload(ui);
	keys(ui);
	forms(ui);
}
