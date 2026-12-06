package normal_node

const (
	FrrV4StartInfo = `frr version 7.2.1
frr defaults traditional
hostname %s
log syslog debugging
service integrated-vtysh-config
!
router ospf
`

	InterfaceV4Command = `interface %s
   ip ospf area 0
   ip ospf network point-to-point
   ip ospf hello-interval 5
   ip ospf dead-interval 20
   ip ospf retransmit-interval 5`

	FrrEndV4Info = `!
line vty
!
`
)

func (n *NormalNode) GenerateOspfV2FrrConfig(routerID int) error {
	return n.GenerateFrrConfig(routerID, "ospfv2")
}
