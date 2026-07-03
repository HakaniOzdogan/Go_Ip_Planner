package service

import (
	"encoding/csv"
	"strings"
)

func exportCSV(response CalculationResponse) string {
	var b strings.Builder
	writer := csv.NewWriter(&b)
	_ = writer.Write([]string{"field", "value"})
	_ = writer.Write([]string{"address", response.Result.Address.Value})
	_ = writer.Write([]string{"netmask", response.Result.Netmask.Value})
	_ = writer.Write([]string{"prefix", itoa(response.Result.Netmask.Prefix)})
	_ = writer.Write([]string{"wildcard", response.Result.Wildcard.Value})
	_ = writer.Write([]string{"network", response.Result.Network.CIDR})
	_ = writer.Write([]string{"broadcast", response.Result.Broadcast.Value})
	_ = writer.Write([]string{"hostMin", response.Result.HostMin.Value})
	_ = writer.Write([]string{"hostMax", response.Result.HostMax.Value})
	_ = writer.Write([]string{"hostsPerNet", utoa(response.Result.HostsPerNet)})
	writer.Flush()
	return b.String()
}

func exportText(response CalculationResponse) string {
	var b strings.Builder
	b.WriteString("IP Calculation\n")
	b.WriteString("Address: " + response.Result.Address.Value + "\n")
	b.WriteString("Netmask: " + response.Result.Netmask.Value + " = " + itoa(response.Result.Netmask.Prefix) + "\n")
	b.WriteString("Wildcard: " + response.Result.Wildcard.Value + "\n")
	b.WriteString("Network: " + response.Result.Network.CIDR + "\n")
	b.WriteString("Broadcast: " + response.Result.Broadcast.Value + "\n")
	b.WriteString("HostMin: " + response.Result.HostMin.Value + "\n")
	b.WriteString("HostMax: " + response.Result.HostMax.Value + "\n")
	b.WriteString("Hosts/Net: " + utoa(response.Result.HostsPerNet) + "\n")
	return b.String()
}
