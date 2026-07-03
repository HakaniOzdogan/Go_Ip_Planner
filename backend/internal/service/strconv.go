package service

import "strconv"

func itoa(value int) string {
	return strconv.Itoa(value)
}

func utoa(value uint64) string {
	return strconv.FormatUint(value, 10)
}
