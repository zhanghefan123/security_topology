//go:build !linux

package link_api

import (
	"context"
	"fmt"

	"zhanghefan123/security_topology/modules/entities/abstract_entities/link"
	"zhanghefan123/security_topology/services/http_server/params/services"
)

func SetPermanentIPv4Neighbors(context.Context, []*link.AbstractLink, services.LinkSetupConfig) error {
	return fmt.Errorf("static IPv4 neighbor setup requires Linux network namespaces")
}
