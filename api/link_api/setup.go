// Package link_api schedules and times startup network operations. Runtime
// handovers and delay updates retain their own ordering and scheduling.
package link_api

import (
	"context"
	"fmt"
	"time"

	"zhanghefan123/security_topology/api/multithread"
	"zhanghefan123/security_topology/modules/entities/abstract_entities/link"
	"zhanghefan123/security_topology/modules/entities/abstract_entities/node"
	"zhanghefan123/security_topology/modules/logger"
	"zhanghefan123/security_topology/services/http_server/params/services"
)

// onCreated records a successful host interface for partial-start cleanup.
func GenerateVethPairs(ctx context.Context, links []*link.AbstractLink, settings services.LinkSetupConfig, onCreated func(string)) error {
	settings, err := settings.Normalized()
	if err != nil {
		return err
	}
	return runLinks(ctx, "veth_create", links, settings.CreateConcurrency, func(l *link.AbstractLink) error {
		if err := l.GenerateVethPair(); err != nil {
			return err
		}
		if onCreated != nil {
			onCreated(l.SourceInterface.IfName)
		}
		return nil
	})
}

func SetVethNamespaces(ctx context.Context, nodes []*node.AbstractNode, settings services.LinkSetupConfig) error {
	settings, err := settings.Normalized()
	if err != nil {
		return err
	}
	return multithread.RunBounded(ctx, "namespace_setup", func(ctx context.Context, abstract *node.AbstractNode) error {
		if abstract == nil {
			return fmt.Errorf("cannot configure a nil node")
		}
		normal, err := abstract.GetNormalNodeFromAbstractNode()
		if err != nil {
			return err
		}
		return timed("namespace_setup", normal.ContainerName, normal.SetVethNamespace)
	}, nodes, multithread.Options{Concurrency: settings.NamespaceConcurrency, FailurePolicy: multithread.StopOnError}, logger.GetLogger("LINK"))
}

func SetLinkParameters(ctx context.Context, links []*link.AbstractLink, settings services.LinkSetupConfig) error {
	settings, err := settings.Normalized()
	if err != nil {
		return err
	}
	return runLinks(ctx, "link_parameters", links, settings.ParametersConcurrency, func(l *link.AbstractLink) error {
		return l.SetLinkParams()
	})
}

func runLinks(ctx context.Context, stage string, links []*link.AbstractLink, limit int, operation func(*link.AbstractLink) error) error {
	return multithread.RunBounded(ctx, stage, func(ctx context.Context, l *link.AbstractLink) error {
		if l == nil || l.SourceInterface == nil || l.TargetInterface == nil {
			return fmt.Errorf("%s: link or interfaces missing", stage)
		}
		name := fmt.Sprintf("%d:%s->%s", l.Id, l.SourceInterface.IfName, l.TargetInterface.IfName)
		return timed(stage, name, func() error { return operation(l) })
	}, links, multithread.Options{Concurrency: limit, FailurePolicy: multithread.StopOnError}, logger.GetLogger("LINK"))
}

func timed(stage, object string, operation func() error) error {
	started := time.Now()
	err := operation()
	entry := logger.GetLogger("LINK").WithField("stage", stage).WithField("object", object).
		WithField("elapsed_ms", float64(time.Since(started).Microseconds())/1000)
	if err != nil {
		entry.WithError(err).Warn("link operation failed")
		return fmt.Errorf("%s %s: %w", stage, object, err)
	}
	entry.Debug("link operation completed")
	return nil
}
