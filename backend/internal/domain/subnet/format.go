package subnet

import "fmt"

func ipv4ToString(value uint32) string {
	return fmt.Sprintf("%d.%d.%d.%d", byte(value>>24), byte(value>>16), byte(value>>8), byte(value))
}

func cidr(network uint32, prefix int) string {
	return fmt.Sprintf("%s/%d", ipv4ToString(network), prefix)
}
