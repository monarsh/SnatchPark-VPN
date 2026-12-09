'use strict';
'require view';
'require form';

// SnatchPark VPN settings (UCI config /etc/config/snatchpark).
// Save & Apply restarts the service (procd reload trigger).

return view.extend({
	render: function() {
		var m, s, o;

		m = new form.Map('snatchpark', _('SnatchPark VPN settings'),
			_('Access rules, sites and subnets are set in the SnatchPark web UI. ' +
			  'A site router is a peer that an admin chose as router of a site subnet.'));

		s = m.section(form.NamedSection, 'main', 'snatchpark');
		s.anonymous = true;

		o = s.option(form.Flag, 'enabled', _('Enable'),
			_('Start the tunnel at boot. The router must be enrolled (Status page).'));
		o.rmempty = false;

		o = s.option(form.Value, 'server', _('Server URL'),
			_('Set by the enroll step. To use another server, log out and enroll again.'));
		o.readonly = true;

		o = s.option(form.Value, 'port', _('UDP port'),
			_('Port for WireGuard, hole punching and STUN. The WAN firewall rule follows it.'));
		o.datatype = 'port';
		o.placeholder = '41641';
		o.rmempty = false;

		return m.render();
	}
});
