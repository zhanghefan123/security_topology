package nodecontrol

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"strconv"
	"time"
)

var controlClient = &http.Client{Timeout: 3 * time.Second, Transport: &http.Transport{
	Proxy: nil, DialContext: (&net.Dialer{Timeout: 2 * time.Second}).DialContext,
	MaxIdleConnsPerHost: 2, IdleConnTimeout: 30 * time.Second,
}, CheckRedirect: func(_ *http.Request, _ []*http.Request) error { return http.ErrUseLastResponse }}

// Call 仅使用后端解析的受管节点地址，不接受前端提供的 URL。
func Call(ctx context.Context, host string, port int, name, path string, data any, result any) error {
	if port < 1 || port > 65535 {
		return fmt.Errorf("%s: 节点控制端口未就绪", name)
	}
	b, err := json.Marshal(data)
	if err != nil {
		return err
	}
	u := "http://" + net.JoinHostPort(host, strconv.Itoa(port)) + path
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, u, bytes.NewReader(b))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := controlClient.Do(req)
	if err != nil {
		return fmt.Errorf("%s %s: %w", name, path, err)
	}
	defer resp.Body.Close()
	var envelope struct {
		Status  string          `json:"status"`
		Message string          `json:"message"`
		Result  json.RawMessage `json:"result"`
	}
	if err = json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&envelope); err != nil {
		return fmt.Errorf("%s: 无法读取节点接口，请更新节点镜像: %w", name, err)
	}
	if resp.StatusCode != http.StatusOK || envelope.Status != "success" {
		return fmt.Errorf("%s %s: %s (HTTP %d)", name, path, envelope.Message, resp.StatusCode)
	}
	if result != nil {
		return json.Unmarshal(envelope.Result, result)
	}
	return nil
}
