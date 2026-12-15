// runner_client.js - the arti run form.
//
// 1. The user drops a dataset folder.  Its folder names give the Ident (dataset_name, and the
//    language ISO, which stays editable for OBT); the folders holding the audio and the text give
//    audio_data and text_data.
// 2. The chosen template (arti-models/templates/*.yaml) is parsed, the identifying fields are set
//    on it, and Redo training overrides the template's redo_training when ticked.
// 3. A JSON copy of that request, the audio filenames and the text files' content go to
//    validate.wasm, the same Go validation arti runs.  Errors are listed at the top of the page.
// 4. Only a request with no errors is uploaded (after asking before replacing a folder that is
//    already in Input) and then submitted to the platform the request's run.platform names,
//    which comes from the template.  A template with no processing steps only uploads.  A dataset chosen from Input instead of dropped is not uploaded: its
//    file list comes from the Worker, and its text files are fetched for validation.
// 5. Instead of data, the user can drop a request YAML file, such as one saved with Download
//    request, to run it on data already in Input.  The request takes the template's place:
//    its language ISO, notify fields and redo training can be edited, and the username becomes the
//    signed-in user's.  Only the request is validated; its data was checked when it was uploaded.
//    Editing run.platform in a downloaded request and dropping it is how a run goes elsewhere.
// The notify fields and template are kept in localStorage for the next run.
(function () {
	'use strict';

	var PLATFORMS = ['runpod', 'runpod_pod', 'modal']; // request.RunPlatforms
	var IDENT = /(?:^|[^A-Za-z0-9])([NOPS][0-9][A-Z0-9]{6})(?=$|[^A-Za-z0-9])/g;
	var AUDIO_EXTS = ['.mp3', '.wav'];
	var TEXT_EXTS = ['.usx', '.sfm', '.usfm'];
	var UPLOAD_CONCURRENCY = 4;
	var UPLOAD_TRIES = 3;
	var DEFAULT_NTFY = 'ntfy/arti2';
	var STORE = 'artiRunner.v1';
	// Request fields that identify the data; a template with nothing else has no processing steps.
	var IDENTIFYING = ['is_new', 'dataset_name', 'use_model', 'username', 'bible_id', 'language_iso', 'alt_language',
		'priority', 'notify_ok', 'notify_err', 'testament', 'audio_data', 'text_data', 'database', 'run'];

	var me = { email: '', username: '', platforms: [] };
	var folder = null; // {root, files: [{path, file}], ident, audio, text, problems: []}
	var requestFile = null; // {name, obj}: a dropped request file, run on data already in Input
	var templateText = '';
	var templateName = '';
	var textCache = new Map(); // path -> Uint8Array
	var useModelFor = null; // the dataset (or request file) the Use model field was last filled for
	var modelBase = ''; // training2.model_base of the template or request file
	var trainedModels = null; // the datasets with a trained modelBase model in Models; null until read
	var busy = false;

	var $ = function (id) { return document.getElementById(id); };

	// ---- messages at the top of the page ----

	function clearMessages() { $('messages').textContent = ''; }

	function showMessage(kind, title, items) {
		var box = document.createElement('div');
		box.className = 'msg ' + kind;
		var head = document.createElement('div');
		head.textContent = title;
		box.appendChild(head);
		if (items && items.length) {
			var ul = document.createElement('ul');
			items.forEach(function (text) {
				var li = document.createElement('li');
				li.textContent = text;
				ul.appendChild(li);
			});
			box.appendChild(ul);
		}
		$('messages').appendChild(box);
		return box;
		box.scrollIntoView({ block: 'nearest' });
	}

	function setProgress(text) { $('progress').textContent = text || ''; }

	// ---- localStorage, which may be unavailable ----

	function loadStore() {
		try { return JSON.parse(localStorage.getItem(STORE) || '{}') || {}; } catch (e) { return {}; }
	}

	function saveStore() {
		try {
			localStorage.setItem(STORE, JSON.stringify({
				notifyOk: $('notifyOk').value, notifyErr: $('notifyErr').value,
				template: $('template').value,
			}));
		} catch (e) { /* the next visit starts with the defaults */ }
	}

	// ---- the server ----

	function api(path, options) {
		return fetch(path, options).then(function (resp) {
			var isJSON = (resp.headers.get('content-type') || '').indexOf('application/json') >= 0;
			return (isJSON ? resp.json() : resp.text()).then(function (body) {
				if (!resp.ok) {
					var message = body && body.error ? body.error : (typeof body === 'string' ? body : resp.statusText);
					throw new Error(message || ('HTTP ' + resp.status));
				}
				return body;
			});
		});
	}

	// ---- the validator ----

	var wasmReady = (function () {
		var go = new Go();
		var load = WebAssembly.instantiateStreaming
			? WebAssembly.instantiateStreaming(fetch('/validate.wasm'), go.importObject)
			: fetch('/validate.wasm').then(function (r) { return r.arrayBuffer(); })
				.then(function (b) { return WebAssembly.instantiate(b, go.importObject); });
		return load.then(function (result) {
			go.run(result.instance); // runs until the page closes; ValidateAll is now defined
		});
	})();

	// ---- reading the dropped folder ----

	function readAllEntries(reader) {
		return new Promise(function (resolve, reject) {
			var all = [];
			(function batch() {
				reader.readEntries(function (entries) {
					if (entries.length === 0) { resolve(all); return; }
					all = all.concat(entries);
					batch();
				}, reject);
			})();
		});
	}

	function walkEntry(entry, out) {
		if (entry.name.charAt(0) === '.') return Promise.resolve(); // .DS_Store and the like
		if (entry.isFile) {
			return new Promise(function (resolve, reject) {
				entry.file(function (file) {
					out.push({ path: entry.fullPath.replace(/^\//, ''), file: file });
					resolve();
				}, reject);
			});
		}
		return readAllEntries(entry.createReader()).then(function (entries) {
			return entries.reduce(function (p, child) {
				return p.then(function () { return walkEntry(child, out); });
			}, Promise.resolve());
		});
	}

	// droppedYAML returns the File when a single .yaml or .yml file (not a folder) was dropped.
	function droppedYAML(dataTransfer) {
		var items = dataTransfer.items;
		if (!items || items.length !== 1) return null;
		var entry = items[0].webkitGetAsEntry ? items[0].webkitGetAsEntry() : null;
		var file = dataTransfer.files[0];
		if (!file || !/\.ya?ml$/i.test(file.name) || (entry && !entry.isFile)) return null;
		return file;
	}

	function filesFromDrop(dataTransfer) {
		var entries = [];
		for (var i = 0; i < dataTransfer.items.length; i++) {
			var entry = dataTransfer.items[i].webkitGetAsEntry && dataTransfer.items[i].webkitGetAsEntry();
			if (entry) entries.push(entry);
		}
		if (entries.length !== 1 || !entries[0].isDirectory) {
			return Promise.reject(new Error('Drop one folder: the root folder of the dataset.'));
		}
		var out = [];
		return walkEntry(entries[0], out).then(function () { return out; });
	}

	function filesFromInput(fileList) {
		var out = [];
		for (var i = 0; i < fileList.length; i++) {
			var f = fileList[i];
			var path = f.webkitRelativePath || f.name;
			if (path.split('/').some(function (part) { return part.charAt(0) === '.'; })) continue;
			out.push({ path: path, file: f });
		}
		return out;
	}

	function ext(path) {
		var name = path.slice(path.lastIndexOf('/') + 1);
		var dot = name.lastIndexOf('.');
		return dot > 0 ? name.slice(dot) : '';
	}

	function dirOf(path) { return path.slice(0, path.lastIndexOf('/')); }

	// group finds the folder and glob for one kind of file; arti reads one folder per kind.
	function group(files, kind, problems) {
		if (files.length === 0) return null;
		var dirs = new Set(files.map(function (f) { return dirOf(f.path); }));
		if (dirs.size > 1) {
			problems.push('The ' + kind + ' files are in ' + dirs.size + ' folders (' + Array.from(dirs).join(', ') +
				'); arti reads them from one folder.');
			return null;
		}
		var exts = new Set(files.map(function (f) { return ext(f.path); }));
		if (exts.size > 1) {
			problems.push('The ' + kind + ' files have different extensions (' + Array.from(exts).join(', ') +
				'); one pattern such as *.mp3 must match them all.');
			return null;
		}
		var dir = Array.from(dirs)[0];
		return { dir: dir, files: files, glob: 's3://Input/' + dir + '/*' + Array.from(exts)[0] };
	}

	function describeFolder(files) {
		var problems = [];
		var root = files.length ? files[0].path.split('/')[0] : '';
		if (files.some(function (f) { return f.path.split('/')[0] !== root || f.path.indexOf('/') < 0; })) {
			problems.push('The files must all be inside one dropped folder.');
		}

		var idents = new Set();
		files.forEach(function (f) {
			dirOf(f.path).split('/').forEach(function (name) {
				var m;
				IDENT.lastIndex = 0;
				while ((m = IDENT.exec(name)) !== null) idents.add(m[1]);
			});
		});
		var ident = '';
		if (idents.size === 0) problems.push('No folder name contains an Ident such as N2ABCDEF.');
		else if (idents.size > 1) problems.push('The folder names contain more than one Ident: ' + Array.from(idents).join(', ') + '.');
		else ident = Array.from(idents)[0];

		function byExt(list) {
			return files.filter(function (f) { return list.indexOf(ext(f.path).toLowerCase()) >= 0; });
		}
		// The same choices precheck.ValidateFilesWASM makes: the more numerous kind, SFM on a tie.
		var mp3 = byExt(['.mp3']), wav = byExt(['.wav']);
		var usx = byExt(['.usx']), sfm = byExt(['.sfm', '.usfm']);
		var audio = group(wav.length > mp3.length ? wav : mp3, 'audio', problems);
		var text = group(usx.length > sfm.length ? usx : sfm, 'text', problems);
		var other = files.length - byExt(AUDIO_EXTS).length - byExt(TEXT_EXTS).length;
		return { root: root, files: files, ident: ident, audio: audio, text: text, other: other, problems: problems };
	}

	// setFolder takes a dropped folder's files (source 'upload') or the objects of a folder already in
	// Input (source 'existing', whose entries have no File: text is fetched from the Worker).
	function setFolder(files, source) {
		clearMessages();
		textCache = new Map();
		requestFile = null;
		if (source === 'upload') $('existing').value = '';
		if (files.length === 0) {
			folder = null;
			showMessage('err', 'The folder has no files.');
		} else {
			folder = describeFolder(files);
			folder.source = source;
			if (folder.problems.length) showMessage('err', 'The folder cannot be used as it is:', folder.problems);
		}
		refreshFields();
	}

	// setRequestFile takes the text of a dropped request file.  It replaces any folder: the request
	// names data already in Input, so nothing is uploaded.
	function setRequestFile(name, text) {
		clearMessages();
		var obj;
		try {
			obj = jsyaml.load(text);
		} catch (e) {
			showMessage('err', name + ' is not valid YAML:', [e.message]);
			return;
		}
		if (obj === null || typeof obj !== 'object' || Array.isArray(obj)) {
			showMessage('err', name + ' is not a request: it is not a YAML mapping.');
			return;
		}
		folder = null;
		textCache = new Map();
		requestFile = { name: name, obj: obj };
		$('existing').value = '';
		$('languageIso').value = typeof obj.language_iso === 'string' ? obj.language_iso : '';
		$('useModel').value = typeof obj.use_model === 'string' && obj.use_model ? obj.use_model :
			(typeof obj.dataset_name === 'string' ? obj.dataset_name : '');
		useModelFor = requestFile;
		$('notifyOk').value = asList(obj.notify_ok).join(', ');
		$('notifyErr').value = asList(obj.notify_err).join(', ');
		var section = trainingSection(obj);
		$('redoTraining').checked = Boolean(section && obj[section].redo_training);
		$('template').disabled = true;
		refreshFields();
		updateTemplateState();
	}

	function asList(value) {
		if (Array.isArray(value)) return value.map(String);
		return typeof value === 'string' && value !== '' ? [value] : [];
	}

	// dataName describes a request's audio_data or text_data for the read-only fields.
	function dataName(data, none) {
		if (!data || typeof data !== 'object') return '';
		if (data[none]) return '(none)';
		var keys = Object.keys(data).filter(function (k) { return data[k] !== '' && data[k] !== false; });
		return keys.map(function (k) { return typeof data[k] === 'string' ? data[k] : k; }).join(', ');
	}

	function chooseExisting(name) {
		if (busy) return;
		if (!name) { folder = null; requestFile = null; clearMessages(); refreshFields(); return; }
		$('folderSummary').textContent = 'Reading Input/' + name + '/…';
		api('/api/dataset?folder=' + encodeURIComponent(name)).then(function (objects) {
			if ($('existing').value !== name) return; // another choice was made meanwhile
			var files = objects.filter(function (o) {
				return !o.key.split('/').some(function (part) { return part.charAt(0) === '.'; });
			}).map(function (o) { return { path: o.key, size: o.size, file: null }; });
			setFolder(files, 'existing');
		}).catch(function (err) {
			clearMessages();
			showMessage('err', 'Cannot read Input/' + name + '/: ' + err.message);
			$('folderSummary').textContent = '';
		});
	}

	function refreshFields() {
		if (!busy) $('template').disabled = Boolean(requestFile);
		if (requestFile) {
			var r = requestFile.obj;
			$('datasetName').value = typeof r.dataset_name === 'string' ? r.dataset_name : '';
			$('audioData').value = dataName(r.audio_data, 'no_audio');
			$('textData').value = dataName(r.text_data, 'no_text');
			$('folderSummary').textContent = 'Request file ' + requestFile.name +
				': runs on data already in Input, and nothing is uploaded. The template is not used.';
			updateRunButton();
			updatePreview();
			return;
		}
		var f = folder;
		$('datasetName').value = f ? f.ident : '';
		$('languageIso').value = f && f.ident ? f.ident.slice(2, 5).toLowerCase() : '';
		if (useModelFor !== f) { // a new dataset starts with its own model
			$('useModel').value = f ? f.ident : '';
			useModelFor = f;
		}
		$('audioData').value = f && f.audio ? f.audio.glob : '';
		$('textData').value = f && f.text ? f.text.glob : '';
		if (!f) {
			$('folderSummary').textContent = '';
		} else {
			var parts = [f.root + ': ' + f.files.length + ' files'];
			if (f.audio) parts.push(f.audio.files.length + ' audio');
			if (f.text) parts.push(f.text.files.length + ' text');
			if (f.other) parts.push(f.other + ' other');
			$('folderSummary').textContent = parts.join(', ') +
				(f.source === 'existing' ? '. Already in Input; nothing is uploaded.' : '. All of them are uploaded.');
		}
		updateRunButton();
		updatePreview();
	}

	// updateRunButton names what the button will do.  A dataset already in Input with a
	// template that has no processing steps has nothing to do.
	function updateRunButton() {
		var obj = null;
		try { obj = baseObject(); } catch (e) { /* reported by Check */ }
		var steps = !obj || hasSteps(obj);
		var existing = Boolean(requestFile) || (folder && folder.source === 'existing');
		var button = $('runButton');
		button.textContent = existing ? (steps ? 'Run' : 'Nothing to run') : (steps ? 'Upload and run' : 'Upload');
		if (!busy) button.disabled = Boolean(existing && !steps);
	}

	// ---- the template and the request ----

	function parseTemplate() {
		var obj = jsyaml.load(templateText || '');
		if (obj === null || obj === undefined) obj = {};
		if (typeof obj !== 'object' || Array.isArray(obj)) throw new Error('Template ' + templateName + ' is not a YAML mapping.');
		return obj;
	}

	// baseObject is what the request is built on: the dropped request file, or else the template.
	function baseObject() {
		return requestFile ? requestFile.obj : parseTemplate();
	}

	function hasSteps(obj) {
		return Object.keys(obj).some(function (k) { return IDENTIFYING.indexOf(k) < 0; });
	}

	function trainingSection(obj) {
		if (obj.training2 && typeof obj.training2 === 'object') return 'training2';
		if (obj.training && typeof obj.training === 'object') return 'training';
		return '';
	}

	// trainsIn reports whether a training section trains: arti trains only when num_epochs is set
	// (training2.num_epochs, or training.mms_adapter.num_epochs) and no_training is not.
	function trainsIn(section, name) {
		if (!section || section.no_training) return false;
		var epochs = name === 'training2' ? section.num_epochs : section.mms_adapter && section.mms_adapter.num_epochs;
		return Number(epochs) > 0;
	}

	function updateTemplateState() {
		var obj = null;
		try { obj = baseObject(); } catch (e) { /* reported by Check */ }
		var section = obj ? trainingSection(obj) : '';
		var trains = section !== '' && trainsIn(obj[section], section);
		var box = $('redoTraining');
		box.disabled = !trains;
		if (!trains) box.checked = false;
		// A run that trains uses its own dataset's model, so Use model is fixed to the dataset.
		var use = $('useModel');
		use.disabled = trains || busy;
		if (trains) use.value = $('datasetName').value;
		var base = obj && obj.training2 && typeof obj.training2.model_base === 'string' ? obj.training2.model_base : '';
		if (base !== modelBase) loadTrainedModels(base);
		updateRunButton();
		updatePreview();
	}

	// loadTrainedModels reads the datasets with a trained base model, for the Use model list.
	function loadTrainedModels(base) {
		modelBase = base;
		trainedModels = null;
		var list = $('trainedModels');
		list.textContent = '';
		updateUseModelHint();
		if (!base) return;
		api('/api/models?base=' + encodeURIComponent(base)).then(function (names) {
			if (modelBase !== base) return; // another template was chosen meanwhile
			trainedModels = names;
			names.forEach(function (n) {
				var opt = document.createElement('option');
				opt.value = n;
				list.appendChild(opt);
			});
			updateUseModelHint();
		}).catch(function () { /* the list only helps; the run reports a missing model */ });
	}

	// updateUseModelHint says when Use model names a dataset with no trained model in Models.  It
	// does not stop the run: an older model kept in its language folder is not listed.
	function updateUseModelHint() {
		var v = $('useModel').value.trim();
		var missing = !$('useModel').disabled && trainedModels && v !== '' && trainedModels.indexOf(v) < 0;
		$('useModelHint').textContent = missing ?
			'There is no trained ' + modelBase + ' model for ' + v + ' in Models (an older one kept by language is not listed).' :
			'The dataset whose trained model the run uses. A template that trains uses this dataset\'s own model.';
	}

	// setUseModel puts use_model just after dataset_name when it names another dataset, and removes
	// it otherwise, and returns the problems with it.
	function setUseModel(req) {
		var v = $('useModel').value.trim();
		var out = {};
		Object.keys(req).forEach(function (k) {
			if (k === 'use_model') return;
			out[k] = req[k];
			if (k === 'dataset_name' && v !== '' && v !== req.dataset_name) out.use_model = v;
		});
		Object.keys(req).forEach(function (k) { delete req[k]; });
		Object.assign(req, out);
		return /[\/\\]/.test(v) ? ['Use model is a dataset name, not a path.'] : [];
	}

	function listField(value) {
		return value.split(',').map(function (s) { return s.trim(); }).filter(function (s) { return s !== ''; });
	}

	// buildRequest returns {request, yaml, errors, steps}.  Errors here are the page's own
	// (missing folder, missing files); the validator adds arti's.
	function buildRequest() {
		if (requestFile) return buildFromRequestFile();
		var errors = [];
		var tmpl = {};
		try { tmpl = parseTemplate(); } catch (e) { errors.push(e.message); }
		if (!templateName) errors.push('Choose a template.');
		if (!folder) errors.push('Drop the dataset folder first.');
		else errors = errors.concat(folder.problems);

		var iso = $('languageIso').value.trim().toLowerCase();
		if (!/^[a-z]{3}$/.test(iso)) errors.push('Language ISO must be 3 letters.');
		var notifyOk = listField($('notifyOk').value);
		var notifyErr = listField($('notifyErr').value);
		if (notifyOk.length === 0) errors.push('Notify OK is empty.');
		if (notifyErr.length === 0) errors.push('Notify error is empty.');

		var noAudio = Boolean(tmpl.audio_data && tmpl.audio_data.no_audio);
		var noText = Boolean(tmpl.text_data && tmpl.text_data.no_text);
		if (folder && !noAudio && !folder.audio && !folder.problems.length) errors.push('The folder has no audio files (.mp3 or .wav).');
		if (folder && !noText && !folder.text && !folder.problems.length) errors.push('The folder has no text files (.usx or .SFM), and the template does not set text_data no_text.');

		// identifying fields first, then the rest of the template in its own order
		var req = {};
		// A folder or a dataset in Input starts a new database: a database can be given only in a
		// dropped request file (database.aws_s3 with is_new false), so the template's is_new and
		// database are not used.
		req.is_new = true;
		req.dataset_name = folder ? folder.ident : '';
		req.username = me.username;
		req.language_iso = iso;
		req.notify_ok = notifyOk;
		req.notify_err = notifyErr;
		req.audio_data = noAudio ? tmpl.audio_data : { aws_s3: folder && folder.audio ? folder.audio.glob : '' };
		req.text_data = noText ? tmpl.text_data : { aws_s3: folder && folder.text ? folder.text.glob : '' };
		Object.keys(tmpl).forEach(function (k) { if (!(k in req) && k !== 'database') req[k] = tmpl[k]; });

		var section = trainingSection(req);
		if ($('redoTraining').checked && section) {
			req[section] = Object.assign({}, req[section], { redo_training: true });
		}
		errors = errors.concat(setUseModel(req));
		errors = errors.concat(setPlatform(req, hasSteps(tmpl), 'The template ' + (templateName || '')));

		var yaml = '# ' + templateName + ' request for ' + (req.dataset_name || '?') + ', from ' + location.host + '\n' +
			jsyaml.dump(req, { lineWidth: -1, noRefs: true });
		return { request: req, yaml: yaml, errors: errors, steps: hasSteps(tmpl) };
	}

	// buildFromRequestFile is buildRequest for a dropped request file: the file's request, with the
	// signed-in user and the edited fields.
	function buildFromRequestFile() {
		var errors = [];
		var req = JSON.parse(JSON.stringify(requestFile.obj));
		var iso = $('languageIso').value.trim().toLowerCase();
		if (!/^[a-z]{3}$/.test(iso)) errors.push('Language ISO must be 3 letters.');
		var notifyOk = listField($('notifyOk').value);
		var notifyErr = listField($('notifyErr').value);
		if (notifyOk.length === 0) errors.push('Notify OK is empty.');
		if (notifyErr.length === 0) errors.push('Notify error is empty.');
		req.username = me.username;
		req.language_iso = iso;
		req.notify_ok = notifyOk;
		req.notify_err = notifyErr;
		var section = trainingSection(req);
		if (section) {
			if ($('redoTraining').checked) {
				req[section] = Object.assign({}, req[section], { redo_training: true });
			} else if (req[section].redo_training) {
				req[section] = Object.assign({}, req[section], { redo_training: false });
			}
		}
		errors = errors.concat(setUseModel(req));
		errors = errors.concat(setPlatform(req, hasSteps(req), requestFile.name));
		var yaml = '# request for ' + (req.dataset_name || '?') + ' from ' + requestFile.name + ', from ' + location.host + '\n' +
			jsyaml.dump(req, { lineWidth: -1, noRefs: true });
		return { request: req, yaml: yaml, errors: errors, steps: hasSteps(req) };
	}

	// setPlatform keeps only run.platform of the request's run section (the run Worker writes the
	// rest when it submits), shows it, and returns the problems with it.  A request with no
	// processing steps is only uploaded, so it needs no platform.
	function setPlatform(req, steps, source) {
		var platform = req.run && typeof req.run === 'object' && typeof req.run.platform === 'string' ? req.run.platform : '';
		if (platform) req.run = { platform: platform };
		else delete req.run;
		$('platform').value = platform ? platformName(platform) : '';
		if (!steps) return [];
		if (!platform) return [source + ' has no run.platform (one of ' + PLATFORMS.join(', ') + '), so it cannot say where to run.'];
		if (PLATFORMS.indexOf(platform) < 0) return [];  // the validator names the allowed values
		if (me.email && me.platforms.indexOf(platform) < 0) {
			return ['run.platform is ' + platform + ', which is not offered here' +
				(me.platforms.length ? ' (offered: ' + me.platforms.join(', ') + ').' : '.')];
		}
		return [];
	}

	// downloadRequest saves the request as shown in Request YAML to the browser's downloads.
	function downloadRequest() {
		var built = buildRequest();
		var base = requestFile ? requestFile.name.replace(/\.ya?ml$/i, '') :
			(built.request.dataset_name || 'request') + '_' + (templateName.replace(/\.ya?ml$/i, '') || 'request');
		var url = URL.createObjectURL(new Blob([built.yaml], { type: 'application/x-yaml' }));
		var a = document.createElement('a');
		a.href = url;
		a.download = base + '.yaml';
		document.body.appendChild(a);
		a.click();
		a.remove();
		setTimeout(function () { URL.revokeObjectURL(url); }, 1000);
	}

	function updatePreview() {
		try { $('yamlPreview').textContent = buildRequest().yaml; } catch (e) { $('yamlPreview').textContent = e.message; }
	}

	function readText(entry) {
		if (textCache.has(entry.path)) return Promise.resolve(textCache.get(entry.path));
		var read = entry.file
			? entry.file.arrayBuffer()
			: fetch('/api/input?key=' + encodeURIComponent(entry.path)).then(function (resp) {
				if (!resp.ok) throw new Error('Cannot read ' + entry.path + ' from Input (' + resp.status + ')');
				return resp.arrayBuffer();
			});
		return read.then(function (buf) {
			var bytes = new Uint8Array(buf);
			textCache.set(entry.path, bytes);
			return bytes;
		});
	}

	// check returns the built request when it has no errors, else shows them and returns null.
	function check() {
		clearMessages();
		var built = buildRequest();
		$('yamlPreview').textContent = built.yaml;
		if (built.errors.length) {
			showMessage('err', 'Fix these before running:', built.errors);
			return Promise.resolve(null);
		}
		setProgress('Checking…');
		if (requestFile) {
			return wasmReady.then(function () {
				var result = window.ValidateRequest(JSON.stringify(built.request));
				setProgress('');
				var errors = (result && result.errors) || [];
				if (errors.length) {
					showMessage('err', 'arti found ' + errors.length + ' problem' + (errors.length === 1 ? '' : 's') + ' in the request:', errors);
					return null;
				}
				return built;
			});
		}
		var textFiles = folder.text && !(built.request.text_data && built.request.text_data.no_text) ? folder.text.files : [];
		var audioNames = folder.audio ? folder.audio.files.map(function (f) { return f.path; }) : [];
		return wasmReady.then(function () {
			return Promise.all(textFiles.map(function (f) {
				return readText(f).then(function (bytes) { return { name: f.path, bytes: bytes }; });
			}));
		}).then(function (texts) {
			var result = window.ValidateAll(JSON.stringify(built.request), audioNames, texts);
			setProgress('');
			var errors = (result && result.errors) || [];
			if (errors.length) {
				showMessage('err', 'arti found ' + errors.length + ' problem' + (errors.length === 1 ? '' : 's') + ':', errors);
				return null;
			}
			return built;
		});
	}

	// ---- upload and submit ----

	function contentType(path) {
		var types = { '.mp3': 'audio/mpeg', '.wav': 'audio/wav', '.usx': 'application/xml', '.sfm': 'text/plain',
			'.usfm': 'text/plain', '.csv': 'text/csv', '.json': 'application/json', '.txt': 'text/plain' };
		return types[ext(path).toLowerCase()] || 'application/octet-stream';
	}

	// uploadOne puts one file straight into Input with its presigned URL (entry.url).  A browser
	// reports a request the bucket's CORS rule refuses only as a network error.
	function uploadOne(entry) {
		var tries = 0;
		function attempt() {
			tries++;
			return fetch(entry.url, {
				method: 'PUT', body: entry.file, headers: { 'content-type': contentType(entry.path) },
			}).then(function (resp) {
				if (resp.ok) return;
				return resp.text().then(function (t) {
					var code = /<Code>([^<]*)<\/Code>/.exec(t);
					throw new Error(entry.path + ': ' + resp.status + (code ? ' ' + code[1] : ''));
				});
			}, function (err) {
				throw new Error(entry.path + ': ' + err.message + ' (if every file fails this way, the input bucket\'s ' +
					'CORS rule does not allow ' + location.origin + '; see article config check)');
			}).catch(function (err) {
				if (tries < UPLOAD_TRIES) {
					return new Promise(function (r) { setTimeout(r, 1000 * tries); }).then(attempt);
				}
				throw err;
			});
		}
		return attempt();
	}

	// uploadURLs asks the Worker for a presigned PUT URL for each file, 1000 at a time, and
	// sets entry.url.
	function uploadURLs(files) {
		var chunks = [];
		for (var i = 0; i < files.length; i += 1000) chunks.push(files.slice(i, i + 1000));
		return chunks.reduce(function (p, chunk) {
			return p.then(function () {
				return api('/api/upload-urls', {
					method: 'POST', headers: { 'content-type': 'application/json' },
					body: JSON.stringify({ keys: chunk.map(function (f) { return f.path; }) }),
				}).then(function (urls) {
					var byKey = new Map(urls.map(function (u) { return [u.key, u.url]; }));
					chunk.forEach(function (f) { f.url = byKey.get(f.path); });
				});
			});
		}, Promise.resolve());
	}

	function uploadAll(files) {
		return uploadURLs(files).then(function () { return uploadFiles(files); });
	}

	function uploadFiles(files) {
		var next = 0, done = 0, failures = [];
		var bytes = files.reduce(function (n, f) { return n + f.file.size; }, 0);
		var sent = 0;
		function show() {
			setProgress('Uploading ' + done + ' of ' + files.length + ' files (' +
				Math.round(sent / 1048576) + ' of ' + Math.round(bytes / 1048576) + ' MB)');
		}
		function worker() {
			if (next >= files.length) return Promise.resolve();
			var entry = files[next++];
			return uploadOne(entry).then(function () {
				sent += entry.file.size;
			}, function (err) {
				failures.push(err.message);
			}).then(function () {
				done++;
				show();
				return worker();
			});
		}
		show();
		var workers = [];
		for (var i = 0; i < UPLOAD_CONCURRENCY; i++) workers.push(worker());
		return Promise.all(workers).then(function () { return failures; });
	}

	function replaceExisting(root) {
		return api('/api/folder?prefix=' + encodeURIComponent(root)).then(function (info) {
			if (!info.count) return true;
			var ok = window.confirm('Input/' + root + '/ already has ' + info.count + ' files.\n\n' +
				'Delete all of them and upload this folder in their place?  The deleted files cannot be recovered.');
			if (!ok) return false;
			setProgress('Deleting ' + info.count + ' files…');
			return api('/api/folder/delete', {
				method: 'POST', headers: { 'content-type': 'application/json' }, body: JSON.stringify({ prefix: root }),
			}).then(function () { return true; });
		});
	}

	function setBusy(on) {
		busy = on;
		['checkButton', 'runButton', 'existing', 'template', 'languageIso', 'useModel', 'notifyOk', 'notifyErr'].forEach(function (id) {
			$(id).disabled = on;
		});
		['requestButton', 'downloadButton'].forEach(function (id) { $(id).disabled = on; });
		if (!on && requestFile) $('template').disabled = true;
		if (on) $('redoTraining').disabled = true; else updateTemplateState();
	}

	function run() {
		if (busy) return;
		setBusy(true);
		var built = null;
		var fromRequest = Boolean(requestFile);
		var existing = fromRequest || (folder && folder.source === 'existing');
		check().then(function (b) {
			built = b;
			if (!built) return null;
			if (existing) return true; // already in Input: no upload, nothing replaced
			return replaceExisting(folder.root);
		}).then(function (go) {
			if (!built) return null;
			if (!go) {
				showMessage('info', 'Nothing was uploaded: Input/' + folder.root + '/ was left as it is.');
				return null;
			}
			if (existing && !built.steps) return null; // the button is disabled for this
			var upload = existing ? Promise.resolve([]) : uploadAll(folder.files);
			return upload.then(function (failures) {
				if (failures.length) {
					showMessage('err', failures.length + ' files did not upload, so the run was not started. Try again:', failures.slice(0, 20));
					return null;
				}
				saveStore();
				if (!built.steps) {
					showMessage('ok', 'Uploaded ' + folder.files.length + ' files to Input/' + folder.root + '/. This template has no processing steps, so no run was started.');
					return null;
				}
				setProgress('Starting the run…');
				return api('/api/submit', {
					method: 'POST', headers: { 'content-type': 'application/json' },
					body: JSON.stringify({ yaml: built.yaml }),
				}).then(function (result) {
					var box = showMessage('ok', (fromRequest ? 'Started the run of ' + requestFile.name + ' on ' :
						existing ? 'Started the run on Input/' + folder.root + '/ on ' :
						'Uploaded ' + folder.files.length + ' files and started the run on ') +
						platformName(result.platform) + ' (id ' + result.id + '). ' +
						'Notify OK and Notify error will hear when it ends.');
					addLogLinks(box, result);
				});
			});
		}).catch(function (err) {
			showMessage('err', err.message || String(err));
		}).then(function () {
			setProgress('');
			setBusy(false);
		});
	}

	function platformName(platform) {
		return platform === 'modal' ? 'Modal' : platform === 'runpod_pod' ? 'RunPod pod' : platform === 'runpod' ? 'RunPod' : platform;
	}

	// addLogLinks adds where to follow the run's log to the message about the submit: the platform's
	// log page and, for Modal, a command that streams the log in any terminal.
	function addLogLinks(box, result) {
		var logs = result && result.logs;
		if (!logs || typeof logs.url !== 'string' || logs.url.indexOf('https://') !== 0) return;
		var line = document.createElement('div');
		line.className = 'logs';
		line.appendChild(document.createTextNode('Follow the log on '));
		var a = document.createElement('a');
		a.href = logs.url;
		a.target = '_blank';
		a.rel = 'noopener';
		a.textContent = platformName(result.platform) + "'s page";
		line.appendChild(a);
		if (result.platform === 'runpod') line.appendChild(document.createTextNode(' (find job ' + result.id + ' under Requests)'));
		if (result.platform === 'runpod_pod') line.appendChild(document.createTextNode(' (pod ' + result.id + ', its Logs tab; it terminates itself when the run ends)'));
		if (typeof logs.command === 'string' && logs.command) {
			line.appendChild(document.createTextNode(', or in a terminal with '));
			var code = document.createElement('code');
			code.textContent = logs.command;
			line.appendChild(code);
		}
		line.appendChild(document.createTextNode('.'));
		box.appendChild(line);
	}

	// ---- wiring ----

	function loadTemplate(name) {
		templateName = name;
		templateText = '';
		if (!name) { updateTemplateState(); return Promise.resolve(); }
		return api('/api/templates/' + encodeURIComponent(name)).then(function (text) {
			if (templateName === name) templateText = text;
			updateTemplateState();
		}).catch(function (err) {
			showMessage('err', 'Cannot read template ' + name + ': ' + err.message);
			updateTemplateState();
		});
	}

	function init() {
		var store = loadStore();

		var dz = $('dropzone');
		dz.addEventListener('dragover', function (e) { e.preventDefault(); dz.classList.add('over'); });
		dz.addEventListener('dragleave', function () { dz.classList.remove('over'); });
		dz.addEventListener('drop', function (e) {
			e.preventDefault();
			dz.classList.remove('over');
			if (busy) return;
			var yamlFile = droppedYAML(e.dataTransfer);
			if (yamlFile) {
				yamlFile.text().then(function (text) { setRequestFile(yamlFile.name, text); }).catch(function (err) {
					clearMessages();
					showMessage('err', 'Cannot read ' + yamlFile.name + ': ' + err.message);
				});
				return;
			}
			$('folderSummary').textContent = 'Reading the folder…';
			filesFromDrop(e.dataTransfer).then(function (files) { setFolder(files, 'upload'); }).catch(function (err) {
				clearMessages();
				showMessage('err', err.message);
				$('folderSummary').textContent = '';
			});
		});
		dz.addEventListener('click', function () { if (!busy) $('folderInput').click(); });
		dz.addEventListener('keydown', function (e) { if (e.key === 'Enter' || e.key === ' ') { e.preventDefault(); $('folderInput').click(); } });
		$('folderInput').addEventListener('change', function () { setFolder(filesFromInput(this.files), 'upload'); this.value = ''; });

		$('useModel').addEventListener('input', updateUseModelHint);
		['languageIso', 'useModel', 'notifyOk', 'notifyErr', 'redoTraining'].forEach(function (id) {
			$(id).addEventListener('input', updatePreview);
			$(id).addEventListener('change', updatePreview);
		});
		$('template').addEventListener('change', function () { loadTemplate(this.value); });
		$('checkButton').addEventListener('click', function () {
			if (busy) return;
			setBusy(true);
			check().then(function (built) {
				if (!built) return;
				var existing = Boolean(requestFile) || folder.source === 'existing';
				showMessage('ok', 'No problems found. ' + (existing ? (built.steps ? 'Ready to run.' : 'This template has no processing steps to run.') :
					(built.steps ? 'Ready to upload and run.' : 'Ready to upload.')));
			}).catch(function (err) { showMessage('err', err.message); })
				.then(function () { setProgress(''); setBusy(false); });
		});
		$('runButton').addEventListener('click', run);
		$('downloadButton').addEventListener('click', downloadRequest);
		$('requestButton').addEventListener('click', function () { if (!busy) $('requestInput').click(); });
		$('requestInput').addEventListener('change', function () {
			var file = this.files[0];
			this.value = '';
			if (!file) return;
			file.text().then(function (text) { setRequestFile(file.name, text); }).catch(function (err) {
				clearMessages();
				showMessage('err', 'Cannot read ' + file.name + ': ' + err.message);
			});
		});
		$('existing').addEventListener('change', function () { chooseExisting(this.value); });

		wasmReady.catch(function (err) { showMessage('err', 'The validator did not load: ' + err.message); });

		api('/api/datasets').then(function (names) {
			var sel = $('existing');
			sel.textContent = '';
			var none = document.createElement('option');
			none.value = '';
			none.textContent = names.length ? '(choose a dataset)' : '(Input is empty)';
			sel.appendChild(none);
			names.forEach(function (n) {
				var opt = document.createElement('option');
				opt.value = n;
				opt.textContent = n;
				sel.appendChild(opt);
			});
		}).catch(function (err) { showMessage('err', 'Cannot list Input: ' + err.message); });

		api('/api/me').then(function (who) {
			me = who;
			$('who').textContent = who.email;
			$('username').value = who.username;
			$('notifyOk').value = store.notifyOk || (who.email + ', ' + DEFAULT_NTFY);
			$('notifyErr').value = store.notifyErr || (who.email + ', ' + DEFAULT_NTFY);
			me.platforms = who.platforms || [];
			if (me.platforms.length === 0) showMessage('err', 'No platform is offered here; ask the operator.');
			updatePreview();
		}).catch(function (err) { showMessage('err', 'Cannot tell who is signed in: ' + err.message); });

		api('/api/templates').then(function (names) {
			var sel = $('template');
			sel.textContent = '';
			names.forEach(function (n) {
				var opt = document.createElement('option');
				opt.value = n;
				opt.textContent = n.replace(/\.yaml$/, '');
				sel.appendChild(opt);
			});
			if (names.length === 0) showMessage('err', 'There are no templates in Models/templates/.');
			var chosen = names.indexOf(store.template) >= 0 ? store.template : (names.indexOf('QA.yaml') >= 0 ? 'QA.yaml' : names[0] || '');
			sel.value = chosen;
			return loadTemplate(chosen);
		}).catch(function (err) { showMessage('err', 'Cannot list the templates: ' + err.message); });
	}

	init();
})();
