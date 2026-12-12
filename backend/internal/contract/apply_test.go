package contract

import (
	"context"
	"encoding/json"
	"testing"

	"coffee-consortium/backend/internal/domain"
	"coffee-consortium/backend/internal/ledger"
)

type fakeStore struct{ m map[string][]byte }

func newFakeStore() *fakeStore { return &fakeStore{m: map[string][]byte{}} }

func (s *fakeStore) Get(_ context.Context, key string) ([]byte, bool, error) {
	v, ok := s.m[key]
	return v, ok, nil
}

func (s *fakeStore) Put(_ context.Context, key string, raw []byte) error {
	s.m[key] = raw
	return nil
}

func tx(id, typ string, role domain.Role, actorID string, payload any) ledger.Transaction {
	raw, _ := json.Marshal(payload)
	return ledger.Transaction{
		ID: id, Type: typ, Payload: raw,
		Actor: ledger.Actor{IdentityID: actorID, Name: actorID, Role: role},
	}
}

// The whole coffee export story, in order, must end SETTLED.
func TestFullWorkflowSettles(t *testing.T) {
	ctx := context.Background()
	st := newFakeStore()
	steps := []ledger.Transaction{
		tx("order-1", TxCreateOrder, domain.RoleExporter, "exporter1",
			CreateOrderPayload{BuyerID: "buyer1", CoffeeGrade: "Yirgacheffe G1", QuantityKg: 1000, UnitPriceUSD: 6.5}),
		tx("tx-2", TxAcceptOrder, domain.RoleBuyer, "buyer1", AcceptOrderPayload{OrderID: "order-1"}),
		tx("tx-3", TxIssueLC, domain.RoleBank, "cbe1", IssueLCPayload{OrderID: "order-1", AmountUSD: 7000}),
		tx("tx-4", TxApproveCustoms, domain.RoleCustoms, "customs1", ApproveCustomsPayload{OrderID: "order-1"}),
		tx("ship-1", TxCreateShipment, domain.RoleShipment, "shipper1",
			CreateShipmentPayload{OrderID: "order-1", TrackingNo: "TRK-001"}),
		tx("tx-6", TxUpdateShipment, domain.RoleShipment, "shipper1",
			UpdateShipmentPayload{ShipmentID: "ship-1", Status: "EXPORTED", Location: "DJIBOUTI"}),
		tx("tx-7", TxConfirmDelivery, domain.RoleBuyer, "buyer1", ConfirmDeliveryPayload{OrderID: "order-1"}),
		tx("tx-8", TxReleasePayment, domain.RoleBank, "cbe1", ReleasePaymentPayload{OrderID: "order-1"}),
	}
	for _, step := range steps {
		if err := Apply(ctx, st, step); err != nil {
			t.Fatalf("%s: %v", step.Type, err)
		}
	}
	order, err := getOrder(ctx, st, "order-1")
	if err != nil {
		t.Fatal(err)
	}
	if order.Status != OrderSettled {
		t.Fatalf("status = %s, want SETTLED", order.Status)
	}
	if order.TotalUSD != 6500 {
		t.Fatalf("total = %v, want 6500", order.TotalUSD)
	}
}

func TestWrongRoleAndWrongOrderAreRefused(t *testing.T) {
	ctx := context.Background()
	st := newFakeStore()

	// A buyer may not create an order.
	err := Apply(ctx, st, tx("order-1", TxCreateOrder, domain.RoleBuyer, "buyer1",
		CreateOrderPayload{BuyerID: "buyer1", CoffeeGrade: "G1", QuantityKg: 10, UnitPriceUSD: 5}))
	if err == nil {
		t.Fatal("buyer creating an order should be refused")
	}

	// Create a real order, then try to skip steps.
	if err := Apply(ctx, st, tx("order-1", TxCreateOrder, domain.RoleExporter, "exporter1",
		CreateOrderPayload{BuyerID: "buyer1", CoffeeGrade: "G1", QuantityKg: 10, UnitPriceUSD: 5})); err != nil {
		t.Fatal(err)
	}
	// Bank cannot issue an LC before the buyer accepts.
	if err := Apply(ctx, st, tx("tx-2", TxIssueLC, domain.RoleBank, "cbe1",
		IssueLCPayload{OrderID: "order-1", AmountUSD: 100})); err == nil {
		t.Fatal("LC before accept should be refused")
	}
	// A different buyer cannot accept someone else's order.
	if err := Apply(ctx, st, tx("tx-3", TxAcceptOrder, domain.RoleBuyer, "buyer2",
		AcceptOrderPayload{OrderID: "order-1"})); err == nil {
		t.Fatal("wrong buyer accepting should be refused")
	}
	// Unknown order is an error, not a silent success.
	if err := Apply(ctx, st, tx("tx-4", TxAcceptOrder, domain.RoleBuyer, "buyer1",
		AcceptOrderPayload{OrderID: "nope"})); err == nil {
		t.Fatal("accepting a missing order should be refused")
	}
}

func TestLCTooSmallIsRefused(t *testing.T) {
	ctx := context.Background()
	st := newFakeStore()
	if err := Apply(ctx, st, tx("order-1", TxCreateOrder, domain.RoleExporter, "exporter1",
		CreateOrderPayload{BuyerID: "buyer1", CoffeeGrade: "G1", QuantityKg: 1000, UnitPriceUSD: 6.5})); err != nil {
		t.Fatal(err)
	}
	if err := Apply(ctx, st, tx("tx-2", TxAcceptOrder, domain.RoleBuyer, "buyer1",
		AcceptOrderPayload{OrderID: "order-1"})); err != nil {
		t.Fatal(err)
	}
	if err := Apply(ctx, st, tx("tx-3", TxIssueLC, domain.RoleBank, "cbe1",
		IssueLCPayload{OrderID: "order-1", AmountUSD: 100})); err == nil {
		t.Fatal("an LC smaller than the order total should be refused")
	}
}
