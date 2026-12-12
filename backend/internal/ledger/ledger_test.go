package ledger

import (
	"testing"
	"time"

	"coffee-consortium/backend/internal/domain"
)

func sampleTx() Transaction {
	return Transaction{
		ID: "tx-1", Type: "CREATE_EXPORT_ORDER", CreatedAt: time.Now().UTC(),
		Actor:     Actor{IdentityID: "exporter1", Name: "exporter1", Role: domain.RoleExporter},
		Payload:   []byte(`{"buyerId":"buyer1"}`),
		Signature: "sig",
	}
}

func TestTransactionHashChangesWhenPayloadChanges(t *testing.T) {
	a := sampleTx()
	if err := a.ComputeHash(); err != nil {
		t.Fatal(err)
	}
	b := sampleTx()
	b.Payload = []byte(`{"buyerId":"someone-else"}`)
	if err := b.ComputeHash(); err != nil {
		t.Fatal(err)
	}
	if a.TxHash == "" || a.TxHash == b.TxHash {
		t.Fatalf("hashes should differ: %q vs %q", a.TxHash, b.TxHash)
	}
	if err := a.ValidateBasic(); err != nil {
		t.Fatalf("a complete transaction should validate: %v", err)
	}
}

func TestBlockHashLinksToPreviousBlock(t *testing.T) {
	tx1 := sampleTx()
	if err := tx1.ComputeHash(); err != nil {
		t.Fatal(err)
	}
	genesis := Block{Index: 0, PrevHash: "", CreatedAt: time.Now().UTC(), Tx: []Transaction{tx1}}
	if err := genesis.ComputeHash(); err != nil {
		t.Fatal(err)
	}
	next := Block{Index: 1, PrevHash: genesis.Hash, CreatedAt: time.Now().UTC(), Tx: []Transaction{tx1}}
	if err := next.ComputeHash(); err != nil {
		t.Fatal(err)
	}
	if genesis.Hash == "" || next.Hash == "" || genesis.Hash == next.Hash {
		t.Fatal("each block should have its own hash")
	}

	// A block whose transaction has no hash must be refused.
	bad := Block{Index: 2, PrevHash: next.Hash, CreatedAt: time.Now().UTC(),
		Tx: []Transaction{{ID: "tx-2"}}}
	if err := bad.ComputeHash(); err == nil {
		t.Fatal("a block with an unhashed transaction should be refused")
	}
}
