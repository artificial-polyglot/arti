// Karaoke for the compare report.  Each heard char of a row's text comparison is a span with
// data-t, the time it is heard (equal and inserted chars).  Deleted chars (del) have no time and are
// marked skipped once the playhead reaches the next timed char.  Characters mode lights one char at
// a time; Words mode lights the run of chars between the transcript's spaces, and falls back to
// characters on a row whose transcript has no spaces.  Uses the shared player's verse hooks.
(function () {
	var mode = 'char';
	var active = null; // {cell, units: [{t, els}], dels: [{t, el}], index, endTS}
	var frame = null;

	function buildRow(cell, endTS) {
		var nodes = cell.querySelectorAll('[data-t], del');
		var timed = [];
		var hasSpace = false;
		var dels = [];
		var pending = [];
		for (var i = 0; i < nodes.length; i++) {
			var n = nodes[i];
			if (n.tagName === 'DEL') {
				pending.push(n);
				continue;
			}
			var t = parseFloat(n.getAttribute('data-t'));
			if (isNaN(t)) continue;
			for (var k = 0; k < pending.length; k++) dels.push({ t: t, el: pending[k] });
			pending = [];
			if (n.textContent === ' ') hasSpace = true;
			timed.push({ t: t, el: n });
		}
		for (var k2 = 0; k2 < pending.length; k2++) dels.push({ t: endTS, el: pending[k2] });
		if (timed.length === 0) return null;

		var units = [];
		var byWord = mode === 'word' && hasSpace;
		var word = null;
		timed.forEach(function (c) {
			if (!byWord) {
				units.push({ t: c.t, els: [c.el] });
			} else if (c.el.textContent === ' ') {
				word = null;
			} else {
				if (word === null) {
					word = { t: c.t, els: [] };
					units.push(word);
				}
				word.els.push(c.el);
			}
		});
		return { cell: cell, units: units, dels: dels, index: -1, endTS: endTS };
	}

	function setUnit(row, index, on) {
		if (index < 0) return;
		row.units[index].els.forEach(function (el) { el.classList.toggle('k-now', on); });
	}

	function clear(row) {
		setUnit(row, row.index, false);
		row.dels.forEach(function (d) { d.el.classList.remove('k-skip'); });
		row.index = -1;
	}

	// lastAtOrBefore returns the last unit whose time is <= t, or -1.
	function lastAtOrBefore(units, t) {
		var lo = 0, hi = units.length - 1, found = -1;
		while (lo <= hi) {
			var mid = (lo + hi) >> 1;
			if (units[mid].t <= t) { found = mid; lo = mid + 1; } else { hi = mid - 1; }
		}
		return found;
	}

	function tick() {
		frame = null;
		if (!active) return;
		var audio = document.getElementById('validateAudio');
		var t = audio.currentTime;
		var index = lastAtOrBefore(active.units, t);
		if (index !== active.index) {
			setUnit(active, active.index, false);
			setUnit(active, index, true);
			active.index = index;
		}
		active.dels.forEach(function (d) { d.el.classList.toggle('k-skip', d.t <= t); });
		frame = requestAnimationFrame(tick);
	}

	function stop() {
		if (frame !== null) cancelAnimationFrame(frame);
		frame = null;
		if (active) clear(active);
		active = null;
	}

	function start(cell, endTS) {
		stop();
		active = buildRow(cell, endTS);
		if (active) frame = requestAnimationFrame(tick);
	}

	window.avOnVerseStart = function (button, beginTS, endTS) {
		var row = button.closest('tr');
		var cell = row ? row.querySelector('.txt') : null;
		if (cell) start(cell, endTS); else stop();
	};
	window.avOnVerseStop = stop;

	var select = document.getElementById('karaokeMode');
	if (select) {
		select.value = mode;
		select.addEventListener('change', function () {
			mode = this.value;
			if (active) start(active.cell, active.endTS);
		});
	}
})();
