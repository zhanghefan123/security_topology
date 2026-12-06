package link_api

import (
	"context"
	"errors"
	"fmt"
	"syscall"

	"github.com/vishvananda/netlink"
	"zhanghefan123/security_topology/api/multithread"
	"zhanghefan123/security_topology/modules/entities/abstract_entities/link"
	"zhanghefan123/security_topology/modules/logger"
)

// RemoveVethPairs cleans up host-side interfaces left by partial startup.
// Container removal normally removes the pair already. Netlink calls cannot
// be interrupted by ctx; the scheduler waits for them before returning.
func RemoveVethPairs(ctx context.Context, links []*link.AbstractLink, concurrency int) error {
	options := multithread.Options{Concurrency: concurrency, FailurePolicy: multithread.ContinueOnError}
	return multithread.RunBounded(ctx, "remove links", func(ctx context.Context, l *link.AbstractLink) error {
		if l == nil {
			return fmt.Errorf("cannot remove a nil link")
		}
		if l.SourceInterface == nil || l.SourceInterface.IfName == "" {
			return fmt.Errorf("remove link %d: source interface missing", l.Id)
		}
		name := fmt.Sprintf("%d:%s", l.Id, l.SourceInterface.IfName)
		return timed("veth_remove", name, func() error {
			veth, err := netlink.LinkByName(l.SourceInterface.IfName)
			if linkAbsent(err) {
				return nil
			}
			if err != nil {
				return err
			}
			if err := ctx.Err(); err != nil {
				return err
			}
			err = netlink.LinkDel(veth)
			// The interface may disappear between lookup and deletion.
			if linkAbsent(err) {
				return nil
			}
			return err
		})
	}, links, options, logger.GetLogger("LINK"))
}

func linkAbsent(err error) bool {
	var notFound netlink.LinkNotFoundError
	return errors.As(err, &notFound) || errors.Is(err, syscall.ENODEV) || errors.Is(err, syscall.ENOENT)
}
