package services

import (
	"bytes"
	"context"
	"errors"
	"math/big"
	"testing"

	"github.com/ethereum/go-ethereum"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/crypto"
)

type fakeCaller struct {
	gotTo   *common.Address
	gotData []byte
	out     []byte
	err     error
}

func (f *fakeCaller) CallContract(_ context.Context, msg ethereum.CallMsg, _ *big.Int) ([]byte, error) {
	f.gotTo = msg.To
	f.gotData = msg.Data
	return f.out, f.err
}

func abiBool(v bool) []byte {
	out := make([]byte, 32)
	if v {
		out[31] = 1
	}
	return out
}

func TestOnChainAccessChecker_CallsAccessWithPatientThenDoctor(t *testing.T) {
	contract := common.HexToAddress("0xAD09eA7657a69b4d58aE352F7cA3814dc33C6f12")
	patient := common.HexToAddress("0x1111111111111111111111111111111111111111")
	doctor := common.HexToAddress("0x2222222222222222222222222222222222222222")

	for _, want := range []bool{true, false} {
		fc := &fakeCaller{out: abiBool(want)}
		got, err := OnChainAccessChecker{Caller: fc, Contract: contract}.HasAccess(context.Background(), patient, doctor)
		if err != nil || got != want {
			t.Fatalf("HasAccess = %v, %v; want %v, nil", got, err, want)
		}
		if fc.gotTo == nil || *fc.gotTo != contract {
			t.Fatalf("call sent to %v, want contract %v", fc.gotTo, contract)
		}
		wantData := append([]byte{}, crypto.Keccak256([]byte("access(address,address)"))[:4]...)
		wantData = append(wantData, common.LeftPadBytes(patient.Bytes(), 32)...)
		wantData = append(wantData, common.LeftPadBytes(doctor.Bytes(), 32)...)
		if !bytes.Equal(fc.gotData, wantData) {
			t.Fatalf("calldata must be access(patient, doctor):\n got %x\nwant %x", fc.gotData, wantData)
		}
	}
}

func TestOnChainAccessChecker_RPCErrorOrBadOutput(t *testing.T) {
	ctx := context.Background()
	a := common.HexToAddress("0x1111111111111111111111111111111111111111")
	if _, err := (OnChainAccessChecker{Caller: &fakeCaller{err: errors.New("rpc down")}}).HasAccess(ctx, a, a); err == nil {
		t.Fatal("RPC error must be returned")
	}
	// no contract code at the address: eth_call returns empty output
	if _, err := (OnChainAccessChecker{Caller: &fakeCaller{out: nil}}).HasAccess(ctx, a, a); err == nil {
		t.Fatal("empty output must be an error, not 'no access' or 'access'")
	}
}

type staticChecker struct {
	allowed bool
	err     error
}

func (s staticChecker) HasAccess(context.Context, common.Address, common.Address) (bool, error) {
	return s.allowed, s.err
}

func TestDoctorHasPatientAccess_FailsClosed(t *testing.T) {
	ctx := context.Background()
	p := "0x1111111111111111111111111111111111111111"
	d := "0x2222222222222222222222222222222222222222"

	restore := SetPatientAccessChecker(nil)
	defer restore()
	if ok, err := DoctorHasPatientAccess(ctx, p, d); ok || !errors.Is(err, ErrAccessCheckUnavailable) {
		t.Fatalf("no checker: got %v, %v; want false, ErrAccessCheckUnavailable", ok, err)
	}

	SetPatientAccessChecker(staticChecker{allowed: true, err: errors.New("timeout")})
	if ok, err := DoctorHasPatientAccess(ctx, p, d); ok || !errors.Is(err, ErrAccessCheckUnavailable) {
		t.Fatalf("checker error: got %v, %v; want false, ErrAccessCheckUnavailable", ok, err)
	}

	SetPatientAccessChecker(staticChecker{allowed: true})
	if ok, err := DoctorHasPatientAccess(ctx, "not-an-address", d); ok || err == nil {
		t.Fatalf("invalid patient address must be rejected, got %v, %v", ok, err)
	}
	if ok, err := DoctorHasPatientAccess(ctx, p, d); !ok || err != nil {
		t.Fatalf("granted: got %v, %v; want true, nil", ok, err)
	}
}
