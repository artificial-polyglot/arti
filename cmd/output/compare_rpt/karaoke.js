// Karaoke for the compare report.  Each heard char of a row's text comparison is a span with
// data-t, the time it is heard (equal and inserted chars).  Deleted chars (del) have no time and are
// marked skipped once the playhead reaches the next timed char.  Character mode lights one char at
// a time; Word mode lights the run of chars between the transcript's spaces, and falls back to
// characters on a row whose transcript has no spaces.  Off lights nothing, but a click still plays
// from the clicked char.  Uses the shared player's verse hooks.
(function () {
	var mode = 'char';
	var active = null; // {cell, units: [{t, els}], dels: [{t, el}], index, endTS}
	var frame = null;
	var playing = null; // {cell, endTS} of the row being played, even when mode is off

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
		playing = { cell: cell, endTS: endTS };
		if (mode === 'off') return;
		active = buildRow(cell, endTS);
		if (active) frame = requestAnimationFrame(tick);
	}

	// Click to play: a click on a heard char plays its row from that char (Character or Off) or from
	// the start of its word (Word); a click on a deleted run plays from the next heard char.  One
	// listener on the table handles every char, through event bubbling.
	var LEAD_IN = 0.15; // seconds before the char's time, so its sound is not clipped

	function clickedTime(row, target) {
		var del = target.closest('del');
		if (del) {
			for (var d = 0; d < row.dels.length; d++) {
				if (row.dels[d].el === del) return row.dels[d].t;
			}
			return null;
		}
		var span = target.closest('[data-t]');
		if (!span) return null;
		for (var u = 0; u < row.units.length; u++) {
			if (row.units[u].els.indexOf(span) >= 0) return row.units[u].t;
		}
		// a space in Word mode belongs to no word: play from the next word
		var t = parseFloat(span.getAttribute('data-t'));
		for (var n = 0; n < row.units.length; n++) {
			if (row.units[n].t >= t) return row.units[n].t;
		}
		return t;
	}

	var table = document.getElementById('diffTable');
	if (table) {
		table.addEventListener('click', function (e) {
			var cell = e.target.closest('.txt');
			if (!cell || !table.contains(cell)) return;
			var selection = window.getSelection ? window.getSelection().toString() : '';
			if (selection.length > 0) return; // copying text, not playing
			var tr = cell.closest('tr');
			var button = tr ? tr.querySelector('button[data-audio]') : null;
			if (!button) return;
			var endTS = parseFloat(button.getAttribute('data-end'));
			var row = buildRow(cell, endTS);
			if (!row) return;
			var t = clickedTime(row, e.target);
			if (t === null || isNaN(t)) return;
			window.playVerseFrom(button, button.getAttribute('data-audio'),
				parseFloat(button.getAttribute('data-begin')), endTS, t - LEAD_IN);
		});
	}

	window.avOnVerseStart = function (button, beginTS, endTS) {
		var row = button.closest('tr');
		var cell = row ? row.querySelector('.txt') : null;
		if (cell) start(cell, endTS); else { stop(); playing = null; }
	};
	window.avOnVerseStop = function () { stop(); playing = null; };

	var select = document.getElementById('karaokeMode');
	if (select) {
		select.value = mode;
		select.addEventListener('change', function () {
			mode = this.value;
			if (playing) start(playing.cell, playing.endTS);
		});
	}
})();
