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
