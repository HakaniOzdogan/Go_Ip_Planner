package service

import "strings"

// normalizeMAC turns whatever separator/casing/padding the OS's arp command
// used ("00-50-56-fb-62-19", "0:50:56:c0:0:8") into one consistent format:
// upper-case, colon-separated, every octet zero-padded to 2 hex digits. This
// is also the exact form ouiVendors is keyed by.
func normalizeMAC(raw string) string {
	parts := strings.FieldsFunc(raw, func(r rune) bool { return r == '-' || r == ':' })
	if len(parts) != 6 {
		return strings.ToUpper(raw)
	}
	for i, p := range parts {
		if len(p) == 1 {
			parts[i] = "0" + p
		}
	}
	return strings.ToUpper(strings.Join(parts, ":"))
}

// ouiVendors maps a MAC's first 3 octets (its Organizationally Unique
// Identifier) to the manufacturer that registered it with the IEEE. This is
// a small, hand-picked subset of common consumer/network gear vendors, not
// the full ~30k-entry IEEE registry — unrecognized prefixes simply return
// no vendor rather than a wrong guess.
var ouiVendors = map[string]string{
	"00:50:56": "VMware",
	"00:0C:29": "VMware",
	"00:1C:42": "Parallels",
	"08:00:27": "VirtualBox",
	"00:15:5D": "Microsoft (Hyper-V)",
	"00:1A:11": "Google",
	"F4:F5:D8": "Google",
	"DA:A1:19": "Google",
	"3C:5A:B4": "Google",
	"A4:77:33": "Google",
	"00:17:88": "Philips Hue",
	"EC:B5:FA": "Apple",
	"F0:18:98": "Apple",
	"A4:83:E7": "Apple",
	"3C:22:FB": "Apple",
	"AC:BC:32": "Apple",
	"D0:81:7A": "Apple",
	"F4:5C:89": "Apple",
	"28:37:37": "Apple",
	"B8:27:EB": "Raspberry Pi Foundation",
	"DC:A6:32": "Raspberry Pi Foundation",
	"E4:5F:01": "Raspberry Pi Foundation",
	"D8:3A:DD": "Raspberry Pi Foundation",
	"18:FE:34": "Espressif (ESP8266/ESP32)",
	"24:6F:28": "Espressif (ESP8266/ESP32)",
	"3C:71:BF": "Espressif (ESP8266/ESP32)",
	"AC:2B:6E": "TP-Link",
	"50:C7:BF": "TP-Link",
	"C4:6E:1F": "TP-Link",
	"E4:3A:6E": "TP-Link",
	"A0:F3:C1": "Netgear",
	"C0:3F:0E": "Netgear",
	"E4:F4:C6": "Netgear",
	"24:A4:3C": "Ubiquiti Networks",
	"74:83:C2": "Ubiquiti Networks",
	"FC:EC:DA": "Ubiquiti Networks",
	"00:1D:D8": "Microsoft",
	"7C:1E:52": "Microsoft",
	"00:03:FF": "Microsoft",
	"AC:22:0B": "Sonos",
	"00:0E:58": "Sonos",
	"FC:A1:83": "Samsung",
	"8C:79:F5": "Samsung",
	"CC:6D:A0": "Samsung",
	"3C:5C:C4": "Samsung",
	"70:5A:0F": "Amazon Technologies",
	"44:65:0D": "Amazon Technologies",
	"AC:63:BE": "Amazon Technologies",
	"B0:7F:B9": "Ubiquiti Networks",
	"00:1B:63": "Apple",
	"00:1E:C2": "Apple",
	"5C:97:F3": "Apple",
	"00:05:CA": "D-Link",
	"1C:7E:E5": "D-Link",
	"CC:B2:55": "D-Link",
	"00:0F:66": "Cisco",
	"00:1B:D4": "Cisco",
	"00:26:99": "Cisco",
	"B4:2E:99": "ASUSTeK",
	"AC:9E:17": "ASUSTeK",
	"04:D9:F5": "ASUSTeK",
	"94:65:2D": "Espressif (ESP8266/ESP32)",
}

// vendorForMAC returns the manufacturer name for a normalized MAC's OUI
// prefix, or "" if it isn't in the curated table above.
func vendorForMAC(mac string) string {
	if len(mac) < 8 {
		return ""
	}
	return ouiVendors[mac[:8]]
}
