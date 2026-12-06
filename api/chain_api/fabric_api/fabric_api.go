package fabric_api

import (
	"bytes"
	"context"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"
	"zhanghefan123/security_topology/configs"
	"zhanghefan123/security_topology/modules/logger"

	"github.com/hyperledger/fabric-gateway/pkg/client"
	"github.com/hyperledger/fabric-gateway/pkg/hash"
	"github.com/hyperledger/fabric-gateway/pkg/identity"
	"github.com/hyperledger/fabric-protos-go-apiv2/gateway"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/status"
)

const (
	mspID        = "Org1MSP"
	peerEndpoint = "dns:///localhost:5051"
	gatewayPeer  = "peer0.org1.example.com"
)

var (
// now = time.Now()
// assetId = fmt.Sprintf("asset%d", now.Unix()*1e3+int64(now.Nanosecond())/1e6)
)

// OpenContract returns ownership of both Gateway and gRPC resources to the task.
func OpenContract(timeout time.Duration, contractName string) (*client.Contract, func() error, error) {
	cryptoPath := filepath.Join(configs.TopConfiguration.PathConfig.FabricNetworkPath,
		"organizations", "peerOrganizations", "org1.example.com")
	conn, err := newGrpcConnection(filepath.Join(cryptoPath, "peers", gatewayPeer, "tls", "ca.crt"))
	if err != nil {
		return nil, nil, err
	}
	fail := func(err error) (*client.Contract, func() error, error) { _ = conn.Close(); return nil, nil, err }
	id, err := newIdentity(filepath.Join(cryptoPath, "users", "User1@org1.example.com", "msp", "signcerts"))
	if err != nil {
		return fail(err)
	}
	sign, err := newSign(filepath.Join(cryptoPath, "users", "User1@org1.example.com", "msp", "keystore"))
	if err != nil {
		return fail(err)
	}
	gw, err := client.Connect(id, client.WithSign(sign), client.WithHash(hash.SHA256),
		client.WithClientConnection(conn), client.WithEvaluateTimeout(timeout),
		client.WithEndorseTimeout(timeout), client.WithSubmitTimeout(timeout), client.WithCommitStatusTimeout(timeout))
	if err != nil {
		return fail(fmt.Errorf("connect Fabric gateway: %w", err))
	}
	chaincodeName, channelName := contractName, os.Getenv("CHANNEL_NAME")
	if chaincodeName == "" {
		chaincodeName = os.Getenv("CHAINCODE_NAME")
	}
	if chaincodeName == "" {
		chaincodeName = "secured"
	}
	if channelName == "" {
		channelName = "mychannel"
	}
	closeClient := func() error { return errors.Join(gw.Close(), conn.Close()) }
	return gw.GetNetwork(channelName).GetContract(chaincodeName), closeClient, nil
}

func newGrpcConnection(tlsCertPath string) (*grpc.ClientConn, error) {
	pem, err := os.ReadFile(tlsCertPath)
	if err != nil {
		return nil, err
	}
	certificate, err := identity.CertificateFromPEM(pem)
	if err != nil {
		return nil, err
	}
	pool := x509.NewCertPool()
	pool.AddCert(certificate)
	return grpc.NewClient(peerEndpoint, grpc.WithTransportCredentials(credentials.NewClientTLSFromCert(pool, gatewayPeer)))
}
func newIdentity(certPath string) (*identity.X509Identity, error) {
	pem, err := readFirstFile(certPath)
	if err != nil {
		return nil, err
	}
	certificate, err := identity.CertificateFromPEM(pem)
	if err != nil {
		return nil, err
	}
	return identity.NewX509Identity(mspID, certificate)
}
func newSign(keyPath string) (identity.Sign, error) {
	pem, err := readFirstFile(keyPath)
	if err != nil {
		return nil, err
	}
	key, err := identity.PrivateKeyFromPEM(pem)
	if err != nil {
		return nil, err
	}
	return identity.NewPrivateKeySign(key)
}
func readFirstFile(dirPath string) ([]byte, error) {
	entries, err := os.ReadDir(dirPath)
	if err != nil {
		return nil, err
	}
	for _, entry := range entries {
		if !entry.IsDir() {
			return os.ReadFile(filepath.Join(dirPath, entry.Name()))
		}
	}
	return nil, fmt.Errorf("no identity file in %s", dirPath)
}

// This type of transaction would typically only be run once by an application the first time it was started after its
// initial deployment. A new version of the chaincode deployed later would likely not need to run an "init" function.
func initLedger(contract *client.Contract) {
	logger.GetLogger("FABRIC").Debugf("\n--> Submit Transaction: InitLedger, function creates the initial set of assets on the ledger \n")

	_, err := contract.SubmitTransaction("InitLedger")
	if err != nil {
		panic(fmt.Errorf("failed to submit transaction: %w", err))
	}

	logger.GetLogger("FABRIC").Debugf("*** Transaction committed successfully\n")
}

// GetAllAssets Evaluate a transaction to query ledger state.
func GetAllAssets(contract *client.Contract) {
	logger.GetLogger("FABRIC").Debug("\n--> Evaluate Transaction: GetAllAssets, function returns all the current assets on the ledger")

	evaluateResult, err := contract.EvaluateTransaction("GetAllAssets")
	if err != nil {
		panic(fmt.Errorf("failed to evaluate transaction: %w", err))
	}
	result := formatJSON(evaluateResult)

	logger.GetLogger("FABRIC").Debugf("*** Result:%s\n", result)
}

// CreateAsset Submit a transaction synchronously, blocking until it has been committed to the ledger.
func CreateAsset(contract *client.Contract, assetId string) error {
	//fmt.Printf("\n--> Submit Transaction: CreateAsset, creates new asset with ID, Color, Size, Owner and AppraisedValue arguments \n")

	startTime := time.Now()
	_, err := contract.SubmitTransaction("CreateAsset", assetId, "yellow", "5", "Tom", "1300")          // 如果没有执行完成就将一直阻塞在这里
	logger.GetLogger("FABRIC").Debugf("submitTransaction finished elapsed %v\n", time.Since(startTime)) // 攻击主节点的时候，最久阻塞了 30 多秒
	if err != nil {
		return fmt.Errorf("failed to submit transaction: %v\n", err)
	} else {
		logger.GetLogger("FABRIC").Debugf("*** Transaction committed successfully\n")
	}
	return nil
}

// ReadAssetByID Evaluate a transaction by assetID to query ledger state.
func ReadAssetByID(contract *client.Contract, assetId string) {
	logger.GetLogger("FABRIC").Debugf("\n--> Evaluate Transaction: ReadAsset, function returns asset attributes\n")

	evaluateResult, err := contract.EvaluateTransaction("ReadAsset", assetId)
	if err != nil {
		panic(fmt.Errorf("failed to evaluate transaction: %w", err))
	}
	result := formatJSON(evaluateResult)

	logger.GetLogger("FABRIC").Debugf("*** Result:%s\n", result)
}

// TransferAssetAsync Submit transaction asynchronously, blocking until the transaction has been sent to the orderer, and allowing
// this thread to process the chaincode response (e.g. update a UI) without waiting for the commit notification
func TransferAssetAsync(contract *client.Contract, assetId string, owner string) {
	//fmt.Printf("\n--> Async Submit Transaction: TransferAsset, updates existing asset owner")

	_, commit, err := contract.SubmitAsync("TransferAsset", client.WithArguments(assetId, owner))
	if err != nil {
		logger.GetLogger("FABRIC").Errorf("failed to submit transaction asynchronously: %v", err)
	}

	//fmt.Printf("\n*** Successfully submitted transaction to transfer ownership from %s to Mark. \n", string(submitResult))
	//fmt.Println("*** Waiting for transaction commit.")

	var commitStatus *client.Status
	if commitStatus, err = commit.Status(); err != nil {
		logger.GetLogger("FABRIC").Errorf("failed to get commit status: %v", err)
	} else if !commitStatus.Successful {
		logger.GetLogger("FABRIC").Errorf("transaction %s failed to commit with status: %d", commitStatus.TransactionID, int32(commitStatus.Code))
	}

	//fmt.Printf("*** Transaction committed successfully\n")
}

// Submit transaction, passing in the wrong number of arguments ,expected to throw an error containing details of any error responses from the smart contract.
func exampleErrorHandling(contract *client.Contract) {
	logger.GetLogger("FABRIC").Debug("Submit UpdateAsset: exercising the expected missing-asset error")

	_, err := contract.SubmitTransaction("UpdateAsset", "asset70", "blue", "5", "Tomoko", "300")
	if err == nil {
		panic("******** FAILED to return an error")
	}

	logger.GetLogger("FABRIC").Debug("caught expected transaction error")

	var endorseErr *client.EndorseError
	var submitErr *client.SubmitError
	var commitStatusErr *client.CommitStatusError
	var commitErr *client.CommitError

	if errors.As(err, &endorseErr) {
		logger.GetLogger("FABRIC").Errorf("Endorse error for transaction %s with gRPC status %v: %s\n", endorseErr.TransactionID, status.Code(endorseErr), endorseErr)
	} else if errors.As(err, &submitErr) {
		logger.GetLogger("FABRIC").Errorf("Submit error for transaction %s with gRPC status %v: %s\n", submitErr.TransactionID, status.Code(submitErr), submitErr)
	} else if errors.As(err, &commitStatusErr) {
		if errors.Is(err, context.DeadlineExceeded) {
			logger.GetLogger("FABRIC").Errorf("Timeout waiting for transaction %s commit status: %s", commitStatusErr.TransactionID, commitStatusErr)
		} else {
			logger.GetLogger("FABRIC").Errorf("Error obtaining commit status for transaction %s with gRPC status %v: %s\n", commitStatusErr.TransactionID, status.Code(commitStatusErr), commitStatusErr)
		}
	} else if errors.As(err, &commitErr) {
		logger.GetLogger("FABRIC").Errorf("Transaction %s failed to commit with status %d: %s\n", commitErr.TransactionID, int32(commitErr.Code), err)
	} else {
		panic(fmt.Errorf("unexpected error type %T: %w", err, err))
	}

	// Any error that originates from a peer or orderer node external to the gateway will have its details
	// embedded within the gRPC status error. The following code shows how to extract that.
	statusErr := status.Convert(err)

	details := statusErr.Details()
	if len(details) > 0 {
		logger.GetLogger("FABRIC").Error("Error Details:")

		for _, detail := range details {
			switch detail := detail.(type) {
			case *gateway.ErrorDetail:
				logger.GetLogger("FABRIC").Errorf("address=%s mspId=%s message=%s", detail.Address, detail.MspId, detail.Message)
			}
		}
	}
}

// Format JSON data
func formatJSON(data []byte) string {
	var prettyJSON bytes.Buffer
	if err := json.Indent(&prettyJSON, data, "", "  "); err != nil {
		panic(fmt.Errorf("failed to parse JSON: %w", err))
	}
	return prettyJSON.String()
}
