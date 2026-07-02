package subnet

func className(ip uint32) string {
	first := byte(ip >> 24)
	switch {
	case first <= 127:
		return "Class A"
	case first <= 191:
		return "Class B"
	case first <= 223:
		return "Class C"
	case first <= 239:
		return "Class D"
	default:
		return "Class E"
	}
}

func isPrivate(ip uint32) bool {
	first := byte(ip >> 24)
	second := byte(ip >> 16)
	switch {
	case first == 10:
		return true
	case first == 172 && second >= 16 && second <= 31:
		return true
	case first == 192 && second == 168:
		return true
	default:
		return false
	}
}
