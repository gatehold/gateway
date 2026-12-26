// Writes ipmatch_node.json: for each IP list entry and client address below, whether the Node.js
// gateway's matcher (soajs.controller mw/mt/utils.js blockContains over the netmask package)
// matches. Run from a soajs.controller checkout, so that netmask resolves to its version:
//   cd soajs.controller && node <path>/ipmatch_node.js > <path>/ipmatch_node.json
"use strict";
const net = require("net");
const Netmask = require(require.resolve("netmask", {"paths": [process.cwd()]})).Netmask;

// soajs.controller 4.3.42 mw/mt/utils.js
function blockContains(block, ip) {
	let family = net.isIP(ip);
	if (family && (family === 6) !== (block.base.indexOf(":") !== -1)) {
		return false;
	}
	return block.contains(ip);
}
// the checkAccess callback: an entry that does not parse, or a contains that throws, is no match
function matches(entry, ip) {
	try {
		let block = new Netmask(entry);
		return !!(block && blockContains(block, ip));
	} catch (e) {
		return false;
	}
}

const entries = [
	"10.0.0.0/8", "10.1.2.3/8", "10.0.0.0/255.0.0.0", "10.0.0.0/255.0.255.0", "10.0.0.0/0.0.0.0",
	"10.0.0.0/255.255.255.255", "10.1", "10.1.2", "010.1.2.3", "10.01.2.3", "0x0a.1.2.3", "0X0A.1.2.3",
	"167838211", "4294967306", "10.0.0.0/", "10.0.0.0/ 8", "10.0.0.0/\t8", "10.0.0.0/8abc", "10.0.0.0/-5",
	"10.0.0.0/0", "10.0.0.0/33", "10.0.0.0/-0", "10.0.0.0/8/9", "10.0.0.0/+8", "10.0.0.0/1e1",
	"10.0.0.0/32.5", "10.0.0.0/08", "10.0.0.0/0x8", "192.0.2.10", "192.0.2.10/32", "192.0.2.0/31",
	"192.0.2.0/30", "0.0.0.0/0", " 10.1.2.3", "10.1.2.3 ", "10.1.2.3.", "1.2.3.08", "1.2.3.07", "0x",
	"", "garbage", "garbage/8", "/8", "10.1.2.256", "0xffffffff", "0xfffffffff", "10.0xff.1", "10.0xffff",
	"10.0.0.0/\u00a08", "10.0.0.0/\u20038", "1\u0660.1.2.3", "198.51.100.0/24", "100.64.1.0/24",
	"::ffff:10.0.0.0/104", "::ffff:100.64.1.0/120", "0:0:0:0:0:ffff:a00:0/104", "2001:db8::/32",
	"2001:DB8::1", "2001:db8::1/128", "2001:db8:aaaa::/48", "fe80::1%eth0", "fe80::/10",
	"fe80::1%eth0/64", "fe80::/10%x", "::1", "::", "::/0", "2001:db8::/-0", "2001:db8::/129",
	"2001:db8::/", "2001:db8::/64abc", "2001:db8::/ 64", "::ffff:10.1", "::10.1.2.3",
	"1:2:3:4:5:6:1.2.3.4", "1:2:3:4:5:6:7:1.2.3.4", "2001:db8::g", "2001:db8::0x1", "2001:db8::+f",
	"2001:db8::-0", "2001:db8::-1", "2001:db8::1g", "2001:db8:: 1", "2001:db8::\u00a01", ":::",
	"1:2:3:4:5:6:7:8:9", "1:2:3:4:5:6:7:8", "1:2:3:4:5:6:7", "2001:0db8:0000:0000:0000:0000:0000:0001",
	"::ffff:010.1.2.3/104", "::ffff:0x0a.1.2.3", "2001:db8::12345", "2001:db8::1:", ":2001:db8::1",
];
const clients = [
	"10.1.2.3", "10.9.9.9", "11.0.0.1", "10.0.0.1", "10.1.0.2", "10.0.0.0", "10.255.255.255",
	"192.0.2.10", "192.0.2.11", "192.0.2.3", "198.51.100.7", "100.64.1.9", "8.1.2.3", "0.0.0.10",
	"10.01.2.3", "010.1.2.3", "0x0a.1.2.3", "0X0A.1.2.3", "167838211", "4294967306", "10.1", "10.1.2",
	"10.1.2.3.", "10.1.2.3/8", "10.1.2.3/32", "10.0.0.0/8", "10.0.0.0/7", "10.1.2.0/24", "10.1.2.3/-1",
	"10.1.2.3/255.255.0.0", "/10.1.2.3", " 10.1.2.3", "10.1.2.3 ", "1.2.3.08", "10.1.2.256",
	"10.1.2.3, 192.0.2.10", "10.1.2.3,192.0.2.10", "10.1.2.3:80", "", "garbage", "abc%x", "1:2",
	"::ffff:10.1.2.3", "0:0:0:0:0:ffff:10.1.2.3", "0:0:0:0:0:FFFF:10.1.2.3", "::FFFF:10.1.2.3",
	"::ffff:a01:203", "::a01:203", "::10.1.2.3", "::ffff:10.1", "::ffff:010.1.2.3", "::ffff:100.64.1.9",
	"0:0:0:0:0:ffff:100.64.1.9", "1:2:3:4:5:6:10.1.2.3", "2001:db8::1", "2001:DB8::1",
	"2001:db8:0:0:0:0:0:1", "2001:0db8::5", "2001:db8:aaaa::5", "2001:db8:bbbb::1", "2001:db8::/48",
	"2001:db8::/16", "2001:db8::1/", "2001:db8::1/abc", "fe80::1", "fe80::1%eth0", "fe80::1%25eth0",
	"fe80::2%eth0", "fe80::1%", "::1", "::", "2001:db8::g", "2001:db8::1g", "2001:db8::+1",
	"2001:db8::-0", "2001:db8:: 1", "[2001:db8::1]", "2001:db8::1:", "2001:db8::12345",
];
const out = {"entries": entries, "clients": clients, "match": []};
for (const e of entries) {
	out.match.push(clients.map((c) => matches(e, c) ? "1" : "0").join(""));
}
process.stdout.write(JSON.stringify(out, null, 1) + "\n");
