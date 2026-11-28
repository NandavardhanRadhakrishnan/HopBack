package store

import (
	"strings"
	"testing"

	"github.com/NandavardhanRadhakrishnan/HopBack/internal/protocol"
)

// TestBatch_HopbackMDExampleApplies keeps the batch example in HOPBACK.md
// honest: agents copy it, so it must decode and apply as written.
func TestBatch_HopbackMDExampleApplies(t *testing.T) {
	md := string(protocol.HopbackMD())
	_, after, found := strings.Cut(md, "`batch` takes a JSON array")
	if !found {
		t.Fatal("HOPBACK.md has no batch section")
	}
	_, block, found := strings.Cut(after, "```json\n")
	if !found {
		t.Fatal("batch section has no json example")
	}
	block, _, _ = strings.Cut(block, "```")

	st := newStore(t)
	for i := 0; i < 5; i++ {
		ok(t)(st.Apply(attr, TaskAdd{Title: "seed", Origin: "user"}))
	}
	for i := 0; i < 2; i++ {
		ok(t)(st.Apply(attr, DecisionAdd{Title: "seed"}))
	}

	ops, err := DecodeBatch(strings.NewReader(block))
	if err != nil {
		t.Fatalf("documented batch example does not decode: %v", err)
	}
	if _, err := st.Apply(attr, ops...); err != nil {
		t.Fatalf("documented batch example does not apply: %v", err)
	}
}
