// The index page's filter: cards whose text has every word typed stay, the rest hide.
(function () {
	var input = document.getElementById("filter");
	if (!input) return;
	var cards = Array.prototype.slice.call(document.querySelectorAll(".card"));
	var groups = Array.prototype.slice.call(document.querySelectorAll(".group"));
	var nothing = document.querySelector(".nothing");
	function apply() {
		var words = input.value.toLowerCase().split(/\s+/).filter(Boolean);
		var any = false;
		cards.forEach(function (card) {
			var text = card.getAttribute("data-search") || "";
			var show = words.every(function (w) { return text.indexOf(w) !== -1; });
			card.hidden = !show;
			any = any || show;
		});
		groups.forEach(function (g) {
			g.hidden = !g.querySelector(".card:not([hidden])");
		});
		if (nothing) nothing.hidden = any;
	}
	input.addEventListener("input", apply);
	var q = new URLSearchParams(location.search).get("q");
	if (q) { input.value = q; apply(); }
})();

// The program's page: a link to a folded part (#changes, #mcp) unfolds it, and so does the page's address ending in one.
(function () {
	function unfold(id) {
		var el = id && document.getElementById(id);
		if (el && el.tagName === "DETAILS") el.open = true;
	}
	document.addEventListener("click", function (e) {
		var a = e.target.closest ? e.target.closest('a[href^="#"]') : null;
		if (a) unfold(a.getAttribute("href").slice(1));
	});
	unfold(location.hash.slice(1));
})();

// The language menu: choosing a language is remembered in a cookie, which the server reads before it looks at the
// browser's Accept-Language (so a visitor who picks English is no longer sent to another language).
(function () {
	document.addEventListener("click", function (e) {
		var a = e.target.closest ? e.target.closest(".langs a[data-lang]") : null;
		if (!a) return;
		document.cookie = "lang=" + a.getAttribute("data-lang") + "; Path=/; Max-Age=31536000; SameSite=Lax";
	});
})();
