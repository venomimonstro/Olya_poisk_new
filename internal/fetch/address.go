// Package fetch provides conservative network-address validation for OLYBot.
// This is one layer of Safe Fetch, not a complete HTTP transport.
package fetch

import "net/netip"

// Deny special-purpose networks conservatively, including documentation,
// benchmarking, transition and translation ranges. Keep this policy updated
// against the IANA special-purpose registries before production.
var denied = []netip.Prefix{
 netip.MustParsePrefix("0.0.0.0/8"), netip.MustParsePrefix("10.0.0.0/8"),
 netip.MustParsePrefix("100.64.0.0/10"), netip.MustParsePrefix("127.0.0.0/8"),
 netip.MustParsePrefix("169.254.0.0/16"), netip.MustParsePrefix("172.16.0.0/12"),
 netip.MustParsePrefix("192.0.0.0/24"), netip.MustParsePrefix("192.0.2.0/24"),
 netip.MustParsePrefix("192.88.99.0/24"), netip.MustParsePrefix("192.168.0.0/16"),
 netip.MustParsePrefix("198.18.0.0/15"), netip.MustParsePrefix("198.51.100.0/24"),
 netip.MustParsePrefix("203.0.113.0/24"), netip.MustParsePrefix("224.0.0.0/3"),
 netip.MustParsePrefix("2001::/23"), netip.MustParsePrefix("2001:db8::/32"),
 netip.MustParsePrefix("2002::/16"), netip.MustParsePrefix("3fff::/20"),
}
var globalV6 = netip.MustParsePrefix("2000::/3")

func PublicAddress(ip netip.Addr, infrastructure []netip.Prefix) bool {
 if !ip.IsValid() || ip.Zone()!="" {return false}
 ip=ip.Unmap()
 if !ip.IsGlobalUnicast() || ip.IsPrivate() || ip.IsLoopback() || ip.IsLinkLocalUnicast(){return false}
 if ip.Is6() && !globalV6.Contains(ip){return false}
 for _,p:=range denied {if p.Contains(ip){return false}}
 for _,p:=range infrastructure {if !p.IsValid() || p.Contains(ip) || (ip.Is4() && p.Contains(netip.AddrFrom16(ip.As16()))){return false}}
 return true
}

// AllAnswersAllowed rejects mixed public/private DNS answers instead of
// silently picking a public address. A transport must dial the validated IP
// directly, preserving the original hostname for TLS and Host.
func AllAnswersAllowed(ips []netip.Addr, infrastructure []netip.Prefix) bool {
 if len(ips)==0 || len(ips)>32{return false}
 for _,ip:=range ips {if !PublicAddress(ip,infrastructure){return false}}
 return true
}
