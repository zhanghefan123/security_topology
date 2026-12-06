package normal_node

const (
	FrrV6StartInfo = `frr version 9.1.0
frr defaults traditional
hostname %s
log syslog informational
service integrated-vtysh-config
!
ipv6 prefix-list OSPF6-BUSINESS seq 10 deny fd00:5e6::/32 le 128
ipv6 prefix-list OSPF6-BUSINESS seq 20 deny fd00:5e7::/32 le 128
ipv6 prefix-list OSPF6-BUSINESS seq 30 deny fd00:5e8::/32 le 128
ipv6 prefix-list OSPF6-BUSINESS seq 40 deny fd00:5e9::/32 le 128
ipv6 prefix-list OSPF6-BUSINESS seq 100 permit any
ipv6 prefix-list PLAIN-IPV6-SERVICE seq 10 permit %s/128
route-map PLAIN-IPV6-SERVICE permit 10
	match ipv6 address prefix-list PLAIN-IPV6-SERVICE
exit
!
interface lo
	ipv6 address %s/128
!
router ospf6
	ospf6 router-id %d.%d.%d.%d
	redistribute connected route-map PLAIN-IPV6-SERVICE
exit
!
`
	InterfaceV6Command = `interface %s
	ipv6 ospf6 advertise prefix-list OSPF6-BUSINESS
	ipv6 ospf6 area 0.0.0.0
	ipv6 ospf6 network point-to-point
	ipv6 ospf6 hello-interval 5
	ipv6 ospf6 dead-interval 20
!
`

	FrrEndV6Info = `
line vty
!
`
)

func (n *NormalNode) GenerateOspfV3FrrConfig(routerID int) error {
	return n.GenerateFrrConfig(routerID, "ospfv3")
}
