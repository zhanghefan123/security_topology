package positionwatch

import (
	"context"
	"encoding/json"
	"math"
	"time"

	clientv3 "go.etcd.io/etcd/client/v3"

	"zhanghefan123/security_topology/modules/entities/real_entities/position_info"
)

// Watcher owns etcd resynchronization and frame validation. Callbacks run
// serially on Run's goroutine; the caller owns topology locks and readiness.
type Watcher struct {
	Client     *clientv3.Client
	Key        string
	Known      map[string]int
	Epoch      time.Time
	MaxAge     time.Duration
	NodeType   string
	Apply      func(time.Time, map[string]*position_info.Position)
	Refresh    func()
	Invalidate func()
	Warnf      func(string, ...interface{})
}

func (w Watcher) Run(ctx context.Context) {
	apply := func(value []byte) {
		var frame struct {
			Version     int   `json:"version"`
			PublishedAt int64 `json:"published_at_ms"`
			Positions   map[string]struct {
				PID       int     `json:"pid"`
				Latitude  float64 `json:"latitude"`
				Longitude float64 `json:"longitude"`
				Altitude  float64 `json:"altitude"`
			} `json:"positions"`
		}
		if err := json.Unmarshal(value, &frame); err != nil || frame.Version != 1 || len(frame.Positions) != len(w.Known) {
			if w.Warnf != nil {
				w.Warnf("ignoring incomplete/invalid satellite position frame")
			}
			return
		}
		stamp := time.UnixMilli(frame.PublishedAt)
		if stamp.Before(w.Epoch) || time.Since(stamp) > w.MaxAge || stamp.After(time.Now().Add(5*time.Second)) {
			return
		}
		positions := make(map[string]*position_info.Position, len(w.Known))
		for name, pid := range w.Known {
			p, exists := frame.Positions[name]
			if !exists || p.PID != pid || p.Altitude <= 0 || math.Abs(p.Latitude) > math.Pi/2+1e-6 || math.Abs(p.Longitude) > math.Pi+1e-6 {
				return
			}
			for _, v := range []float64{p.Latitude, p.Longitude, p.Altitude} {
				if math.IsNaN(v) || math.IsInf(v, 0) {
					return
				}
			}
			positions[name] = &position_info.Position{NodeType: w.NodeType, Latitude: p.Latitude, Longitude: p.Longitude, Altitude: p.Altitude}
		}

		if ctx.Err() == nil {
			w.Apply(stamp, positions)
		}
	}
	for ctx.Err() == nil {
		w.Refresh()
		readCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
		snapshot, err := w.Client.Get(readCtx, w.Key)
		cancel()
		if err == nil {
			for _, kv := range snapshot.Kvs {
				apply(kv.Value)
			}
			watchCtx, stopWatch := context.WithCancel(ctx)
			watch := w.Client.Watch(watchCtx, w.Key, clientv3.WithRev(snapshot.Header.Revision+1))
			ticker := time.NewTicker(time.Second)
		watchLoop:
			for {
				select {
				case <-ctx.Done():
					break watchLoop
				case <-ticker.C:
					w.Refresh()
				case response, ok := <-watch:
					if !ok {
						break watchLoop
					}
					if err = response.Err(); err != nil {
						break watchLoop
					}
					for _, event := range response.Events {
						if event.Type == clientv3.EventTypePut {
							apply(event.Kv.Value)
						} else {
							w.Invalidate()
							w.Refresh()
						}
					}
				}
			}
			ticker.Stop()
			stopWatch()
		}
		if ctx.Err() != nil {
			return
		}
		if err != nil {
			if w.Warnf != nil {
				w.Warnf("satellite frame watch: %v; resynchronizing", err)
			}
		}
		timer := time.NewTimer(time.Second)
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-timer.C:
		}
	}
}
