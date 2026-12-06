package network

import (
	"net"
)

func GetAvailablePort() (port int, err error) {
	// 在 0 端口上监听，操作系统会分配一个可用端口
	listener, err := net.Listen("tcp", ":0")
	if err != nil {
		return 0, err
	}

	// 获取分配的地址，解析出端口号
	addr := listener.Addr().(*net.TCPAddr)
	port = addr.Port

	// 端口在返回前会关闭，因此仍存在 TOCTOU 窗口；调用方若需保证端口可用，
	// 应在自身逻辑中完成绑定。这里至少把关闭错误如实返回，不再静默丢弃。
	if closeErr := listener.Close(); closeErr != nil && err == nil {
		err = closeErr
	}
	return port, err
}
