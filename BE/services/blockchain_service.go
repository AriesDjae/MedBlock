package services

import (
	"context"
	"errors"
	"os"
	"strings"
	"sync"

	"github.com/ethereum/go-ethereum"
	"github.com/ethereum/go-ethereum/accounts/abi"
	"github.com/ethereum/go-ethereum/common"

	"be/config"
	"be/utils"
)

// ErrAccessCheckUnavailable means the backend cannot ask the MedBloc contract whether a patient
// granted a doctor access (no RPC, no contract address, or the call failed). Callers must treat it
// as "not allowed": record creation fails closed rather than trusting the doctor.
var ErrAccessCheckUnavailable = errors.New("patient access check unavailable")

// PatientAccessChecker reports whether patient has granted doctor access.
type PatientAccessChecker interface {
	HasAccess(ctx context.Context, patient, doctor common.Address) (bool, error)
}

var (
	accessCheckerMu sync.RWMutex
	accessChecker   PatientAccessChecker
)

// SetPatientAccessChecker installs the checker used by DoctorHasPatientAccess and returns a
// function that restores the previous one (for tests).
func SetPatientAccessChecker(c PatientAccessChecker) (restore func()) {
	accessCheckerMu.Lock()
	prev := accessChecker
	accessChecker = c
	accessCheckerMu.Unlock()
	return func() {
		accessCheckerMu.Lock()
		accessChecker = prev
		accessCheckerMu.Unlock()
	}
}

// DoctorHasPatientAccess asks the configured checker whether patient granted doctor access.
// Both addresses must be 0x-prefixed 20-byte hex.
func DoctorHasPatientAccess(ctx context.Context, patient, doctor string) (bool, error) {
	if !utils.IsWalletAddress(patient) || !utils.IsWalletAddress(doctor) {
		return false, errors.New("invalid patient or doctor address")
	}
	accessCheckerMu.RLock()
	c := accessChecker
	accessCheckerMu.RUnlock()
	if c == nil {
		return false, ErrAccessCheckUnavailable
	}
	allowed, err := c.HasAccess(ctx, common.HexToAddress(patient), common.HexToAddress(doctor))
	if err != nil {
		return false, errors.Join(ErrAccessCheckUnavailable, err)
	}
	return allowed, nil
}

// medblocAccessABI is the slice of the MedBloc ABI the backend reads:
// mapping(address => mapping(address => bool)) public access; // patient => doctor
const medblocAccessABI = `[{"inputs":[{"internalType":"address","name":"","type":"address"},{"internalType":"address","name":"","type":"address"}],"name":"access","outputs":[{"internalType":"bool","name":"","type":"bool"}],"stateMutability":"view","type":"function"}]`

var parsedAccessABI = func() abi.ABI {
	a, err := abi.JSON(strings.NewReader(medblocAccessABI))
	if err != nil {
		panic(err)
	}
	return a
}()

// OnChainAccessChecker reads access[patient][doctor] from the MedBloc contract, the same rule the
// contract's addRecord enforces. Reading a public mapping does not depend on msg.sender, so the
// answer cannot be spoofed by the caller.
type OnChainAccessChecker struct {
	Caller   ethereum.ContractCaller
	Contract common.Address
}

func (o OnChainAccessChecker) HasAccess(ctx context.Context, patient, doctor common.Address) (bool, error) {
	data, err := parsedAccessABI.Pack("access", patient, doctor)
	if err != nil {
		return false, err
	}
	to := o.Contract
	out, err := o.Caller.CallContract(ctx, ethereum.CallMsg{To: &to, Data: data}, nil)
	if err != nil {
		return false, err
	}
	res, err := parsedAccessABI.Unpack("access", out)
	if err != nil {
		return false, err
	}
	if len(res) != 1 {
		return false, errors.New("unexpected access() result")
	}
	allowed, ok := res[0].(bool)
	if !ok {
		return false, errors.New("unexpected access() result type")
	}
	return allowed, nil
}

// InitPatientAccessChecker wires the on-chain checker from config.EthClient and
// MEDBLOC_CONTRACT_ADDRESS. If either is missing, no checker is installed and record creation
// is refused until they are configured.
func InitPatientAccessChecker() {
	addr := strings.TrimSpace(os.Getenv("MEDBLOC_CONTRACT_ADDRESS"))
	if config.EthClient == nil || !utils.IsWalletAddress(addr) {
		utils.Logger.Warn("patient access check disabled (need RPC_URL and MEDBLOC_CONTRACT_ADDRESS); POST /api/medical-record will return 503")
		return
	}
	SetPatientAccessChecker(OnChainAccessChecker{Caller: config.EthClient, Contract: common.HexToAddress(addr)})
	utils.Logger.WithField("contract", addr).Info("patient access check reads MedBloc.access on-chain")
}
