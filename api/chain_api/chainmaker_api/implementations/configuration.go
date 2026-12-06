package implementations

import (
	"fmt"
	"path/filepath"
	"strings"
	"zhanghefan123/security_topology/configs"
)

type ClientConfiguration struct {
	SdkConfigPath       string
	RuntimeType         string
	ContractName        string
	Version             string
	ByteCodePath        string
	ChainId             string
	OrgId               string
	UserTlsCrtFilePath  string
	UserTlsKeyFilePath  string
	UserSignCrtFilePath string
	UserSignKeyFilePath string
	AdminKeyFilePaths   string
	AdminCertFilePaths  string
	PayerKeyFilePath    string
	PayerCrtFilePath    string
	PayerOrgId          string
	AdminOrgIds         string
	Params              string
	GasLimit            uint64
	Timeout             int64
	SyncResult          bool
}

func NewClientConfiguration(contractName string) (*ClientConfiguration, error) {
	run := configs.TopConfiguration.StartTopologyParams.ChainMakerRuntime
	if err := run.RequireReady(); err != nil {
		return nil, err
	}
	keys, certs := make([]string, 0, run.NodeCount), make([]string, 0, run.NodeCount)
	for id := 1; id <= run.NodeCount; id++ {
		admin := filepath.Join(run.CryptoDir(), fmt.Sprintf("wx-org%d.chainmaker.org", id), "user", "admin1")
		keys = append(keys, filepath.Join(admin, "admin1.sign.key"))
		certs = append(certs, filepath.Join(admin, "admin1.sign.crt"))
	}
	return &ClientConfiguration{
		SdkConfigPath:       run.SDKConfig(),
		RuntimeType:         "WASMER",
		ContractName:        contractName,
		Version:             "1.0",
		ByteCodePath:        "./testdata/demos/claim-wasm-demo/rust-fact-2.0.0.wasm",
		ChainId:             "",
		OrgId:               "",
		UserTlsCrtFilePath:  "",
		UserTlsKeyFilePath:  "",
		UserSignCrtFilePath: "",
		UserSignKeyFilePath: "",
		AdminKeyFilePaths:   strings.Join(keys, ","),
		AdminCertFilePaths:  strings.Join(certs, ","),
		PayerKeyFilePath:    "",
		AdminOrgIds:         "",
		Params:              "{}",
		GasLimit:            0,
		Timeout:             10,
		SyncResult:          true,
	}, nil
}
