package runtime

import (
	"net"
	"sort"
	"strconv"
	"strings"
)

type Address struct {
	Interface string `json:"interface"`
	IP        string `json:"ip"`
	Kind      string `json:"kind"`
	URL       string `json:"url"`
	Listening bool   `json:"listening"`
}

func Addresses(host string, port int, running bool) ([]Address, error) {
	interfaces, err := net.Interfaces()
	if err != nil {
		return nil, err
	}
	result := []Address{}
	for _, iface := range interfaces {
		if iface.Flags&net.FlagUp == 0 {
			continue
		}
		addresses, err := iface.Addrs()
		if err != nil {
			continue
		}
		for _, a := range addresses {
			ip, _, err := net.ParseCIDR(a.String())
			if err != nil {
				continue
			}
			kind := "lan"
			if ip.IsLoopback() {
				kind = "loopback"
			} else if ip.IsLinkLocalUnicast() {
				kind = "link-local"
			} else if !ip.IsPrivate() {
				kind = "other"
			}
			for _, prefix := range []string{"utun", "tun", "tap", "docker", "veth", "virbr", "bridge"} {
				if strings.HasPrefix(iface.Name, prefix) {
					kind = "virtual"
				}
			}
			listening := running && (host == ip.String() || host == "0.0.0.0" && ip.To4() != nil || host == "::" && ip.To4() == nil)
			ipString := ip.String()
			if ip.IsLinkLocalUnicast() && ip.To4() == nil {
				ipString += "%" + iface.Name
				listening = false
			}
			result = append(result, Address{iface.Name, ip.String(), kind, "http://" + net.JoinHostPort(ipString, strconv.Itoa(port)), listening})
		}
	}
	sort.Slice(result, func(i, j int) bool {
		if result[i].Kind != result[j].Kind {
			return result[i].Kind < result[j].Kind
		}
		return result[i].IP < result[j].IP
	})
	return result, nil
}
