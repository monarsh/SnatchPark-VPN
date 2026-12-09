'use strict';
'require view';
'require rpc';
'require poll';
'require ui';
'require dom';

// SnatchPark VPN status page: enroll, status, peers and paths.
// Data comes from the rpcd plugin /usr/libexec/rpcd/snatchpark.

var callStatus = rpc.declare({ object: 'snatchpark', method: 'status' });
var callLogin = rpc.declare({
	object: 'snatchpark', method: 'login',
	params: [ 'server', 'authkey', 'hostname' ]
});
var callLogout = rpc.declare({ object: 'snatchpark', method: 'logout' });
var callRestart = rpc.declare({ object: 'snatchpark', method: 'restart' });

// Same tones as the web UI chips.
var TONES = {
	ok: '#2f9e6e', warn: '#e0a13c', err: '#e05555', info: '#4f9cf0', dim: '#888888'
};

function chip(text, tone) {
	var c = TONES[tone] || TONES.dim;
	return E('span', {
		'style': 'display:inline-block;padding:1px 9px;border-radius:999px;font-weight:700;' +
			'font-size:90%;color:' + c + ';border:1px solid ' + c + ';'
	}, text);
}

function pathChip(p) {
	if (!p.online) return chip(_('offline'), 'err');
	if (p.path === 'direct') return chip(_('direct'), 'ok');
	if (p.path === 'relay') return chip(_('relay'), 'warn');
	return chip(p.path || _('searching'), 'dim');
}

function bytes(n) {
	var u = [ 'B', 'KiB', 'MiB', 'GiB', 'TiB' ], i = 0;
	n = +n || 0;
	while (n >= 1024 && i < u.length - 1) { n /= 1024; i++; }
	return (i ? n.toFixed(1) : n) + ' ' + u[i];
}

function row(label, value) {
	return E('tr', { 'class': 'tr' }, [
		E('td', { 'class': 'td left', 'width': '33%' }, label),
		E('td', { 'class': 'td left' }, value)
	]);
}

function list(a) {
	return (a && a.length) ? a.join(', ') : '-';
}

return view.extend({
	mode: null,

	load: function() {
		return callStatus().catch(function(e) { return { error: String(e) }; });
	},

	handleLogin: function(ev) {
		var server = document.getElementById('sp-server').value.trim();
		var authkey = document.getElementById('sp-authkey').value.trim();
		var hostname = document.getElementById('sp-hostname').value.trim();
		if (!server || !authkey) {
			ui.addNotification(null, E('p', _('Server and auth key are required.')), 'warning');
			return;
		}
		return callLogin(server, authkey, hostname).then(L.bind(function(res) {
			if (res && res.ok) {
				ui.addNotification(null, E('pre', res.output || _('Enrolled.')), 'info');
				this.mode = null;
				return this.refresh();
			}
			ui.addNotification(null, E('pre', (res && res.output) || _('Enroll failed.')), 'danger');
		}, this));
	},

	handleLogout: function(ev) {
		if (!confirm(_('Log out this router from the VPN? The peer state is deleted.')))
			return;
		return callLogout().then(L.bind(function() {
			this.mode = null;
			return this.refresh();
		}, this));
	},

	handleRestart: function(ev) {
		return callRestart().then(L.bind(function() { return this.refresh(); }, this));
	},

	renderEnroll: function(st) {
		return E('div', { 'class': 'cbi-section' }, [
			E('h3', _('Enroll this router')),
			E('p', { 'class': 'cbi-section-descr' },
				_('Create an auth key in the SnatchPark web UI (Auth Keys page), then enter it here.')),
			E('div', { 'class': 'cbi-value' }, [
				E('label', { 'class': 'cbi-value-title', 'for': 'sp-server' }, _('Server URL')),
				E('div', { 'class': 'cbi-value-field' },
					E('input', { 'id': 'sp-server', 'type': 'text', 'class': 'cbi-input-text',
						'placeholder': 'https://vpn.example.com', 'value': st.server || '' }))
			]),
			E('div', { 'class': 'cbi-value' }, [
				E('label', { 'class': 'cbi-value-title', 'for': 'sp-authkey' }, _('Auth key')),
				E('div', { 'class': 'cbi-value-field' },
					E('input', { 'id': 'sp-authkey', 'type': 'password', 'class': 'cbi-input-password',
						'placeholder': 'spk_...' }))
			]),
			E('div', { 'class': 'cbi-value' }, [
				E('label', { 'class': 'cbi-value-title', 'for': 'sp-hostname' }, _('Device name')),
				E('div', { 'class': 'cbi-value-field' },
					E('input', { 'id': 'sp-hostname', 'type': 'text', 'class': 'cbi-input-text',
						'placeholder': _('router host name') }))
			]),
			E('div', { 'class': 'cbi-page-actions' },
				E('button', { 'class': 'btn cbi-button cbi-button-apply',
					'click': ui.createHandlerFn(this, 'handleLogin') }, _('Enroll')))
		]);
	},

	renderStopped: function(st) {
		return E('div', { 'class': 'cbi-section' }, [
			E('h3', _('Service')),
			E('p', {}, [
				chip(st.enabled ? _('starting') : _('stopped'), st.enabled ? 'warn' : 'dim'), ' ',
				st.enabled ? _('The service is starting or cannot run. Check the system log.')
					: _('This router is enrolled. Turn on "Enable" in Settings to start the tunnel.')
			]),
			E('div', { 'class': 'cbi-page-actions' }, [
				E('button', { 'class': 'btn cbi-button cbi-button-reload',
					'click': ui.createHandlerFn(this, 'handleRestart') }, _('Restart')), ' ',
				E('button', { 'class': 'btn cbi-button cbi-button-remove',
					'click': ui.createHandlerFn(this, 'handleLogout') }, _('Log out'))
			])
		]);
	},

	renderRunning: function(st) {
		var s = st.status || {};
		var peers = (s.peers || []).map(function(p) {
			return E('tr', { 'class': 'tr' }, [
				E('td', { 'class': 'td' }, p.name),
				E('td', { 'class': 'td' }, p.overlay_ip),
				E('td', { 'class': 'td' }, pathChip(p)),
				E('td', { 'class': 'td' }, p.addr || '-'),
				E('td', { 'class': 'td' }, p.latency_ms ? p.latency_ms + ' ms' : '-'),
				E('td', { 'class': 'td' }, list(p.allowed_ips))
			]);
		});
		var nat = (s.site_nat || []).map(function(m) { return m.mapped + ' ↔ ' + m.real; });

		return E('div', {}, [
			E('div', { 'class': 'cbi-section' }, [
				E('h3', _('This router')),
				E('table', { 'class': 'table' }, [
					row(_('State'), s.approved ? chip(_('connected'), 'ok')
						: chip(_('waiting for approval'), 'warn')),
					row(_('Server'), s.server || '-'),
					row(_('Name'), s.name || '-'),
					row(_('Overlay IP'), s.overlay_ip || '-'),
					row(_('Endpoints'), list(s.endpoints)),
					row(_('TURN relay'), s.relay_addr || '-'),
					row(_('Routes'), list(s.routes)),
					row(_('Site NAT (mapped ↔ real)'), nat.length ? nat.join(', ') : '-'),
					row(_('Traffic'), _('rx %s, tx %s, dropped %d packets')
						.format(bytes(s.rx_bytes), bytes(s.tx_bytes), s.dropped || 0)),
					s.last_error ? row(_('Last error'), chip(s.last_error, 'err')) : '',
					s.message ? row(_('Message'), s.message) : ''
				])
			]),
			E('div', { 'class': 'cbi-section' }, [
				E('h3', _('Peers')),
				E('table', { 'class': 'table' }, [
					E('tr', { 'class': 'tr table-titles' }, [
						E('th', { 'class': 'th' }, _('Peer')),
						E('th', { 'class': 'th' }, _('Overlay IP')),
						E('th', { 'class': 'th' }, _('Path')),
						E('th', { 'class': 'th' }, _('Address')),
						E('th', { 'class': 'th' }, _('Latency')),
						E('th', { 'class': 'th' }, _('Allowed IPs'))
					])
				].concat(peers.length ? peers : [
					E('tr', { 'class': 'tr placeholder' },
						E('td', { 'class': 'td', 'colspan': 6 }, E('em', _('No peers this router may reach.'))))
				]))
			]),
			E('div', { 'class': 'cbi-page-actions' }, [
				E('button', { 'class': 'btn cbi-button cbi-button-reload',
					'click': ui.createHandlerFn(this, 'handleRestart') }, _('Restart')), ' ',
				E('button', { 'class': 'btn cbi-button cbi-button-remove',
					'click': ui.createHandlerFn(this, 'handleLogout') }, _('Log out'))
			])
		]);
	},

	renderBody: function(st) {
		if (st.error)
			return E('div', { 'class': 'alert-message warning' },
				_('Cannot read the VPN status: %s').format(st.error));
		if (st.running) return this.renderRunning(st);
		if (st.enrolled) return this.renderStopped(st);
		return this.renderEnroll(st);
	},

	modeOf: function(st) {
		return st.error ? 'error' : st.running ? 'running' : st.enrolled ? 'stopped' : 'enroll';
	},

	update: function(st) {
		var mode = this.modeOf(st);
		// Do not redraw the enroll form while the user types.
		if (mode === 'enroll' && this.mode === 'enroll')
			return;
		this.mode = mode;
		dom.content(document.getElementById('sp-body'), this.renderBody(st));
	},

	refresh: function() {
		return callStatus()
			.catch(function(e) { return { error: String(e) }; })
			.then(L.bind(this.update, this));
	},

	render: function(st) {
		var root = E('div', {}, [
			E('h2', {}, [
				E('img', { 'src': L.resource('snatchpark/logo.png'), 'alt': '',
					'style': 'height:28px;vertical-align:middle;margin-right:8px' }),
				_('SnatchPark VPN')
			]),
			E('div', { 'class': 'cbi-map-descr' },
				_('Peer-to-peer VPN. Peers connect directly through NAT; the TURN relay is the last option.')),
			E('div', { 'id': 'sp-body' })
		]);
		this.mode = this.modeOf(st);
		dom.content(root.lastChild, this.renderBody(st));
		poll.add(L.bind(this.refresh, this), 5);
		return root;
	},

	handleSaveApply: null,
	handleSave: null,
	handleReset: null
});
