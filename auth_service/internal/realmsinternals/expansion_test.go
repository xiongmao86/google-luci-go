package realmsinternals

import (
	"testing"

	. "github.com/smartystreets/goconvey/convey"
	"go.chromium.org/luci/common/data/stringset"
	realmsconf "go.chromium.org/luci/common/proto/realms"
	"go.chromium.org/luci/server/auth/service/protocol"
)

func TestConditionsSet(t *testing.T) {
	Convey("works", t, func() {
		restriction := func(attr string, values []string) *realmsconf.Condition {
			return &realmsconf.Condition{
				Op: &realmsconf.Condition_Restrict{
					Restrict: &realmsconf.Condition_AttributeRestriction{
						Attribute: attr,
						Values:    values,
					},
				},
			}
		}
		cs := &ConditionsSet{
			normalized:        map[string]*conditionMapTuple{},
			indexMapping:      map[string]uint32{},
			serializedKeysMap: map[string]string{},
			attrKeys:          &stringset.Set{},
			finalized:         false,
		}

		r1 := restriction("b", []string{"1", "2"})
		r2 := restriction("a", []string{"2", "1", "1"})
		r3 := restriction("a", []string{"1", "2"})
		r4 := restriction("a", []string{"3", "4"})

		cs.addCond(r1)
		cs.addCond(r2)
		cs.addCond(r3)
		cs.addCond(r4)
		out := cs.finalize()
		So(out, ShouldResemble, []*protocol.Condition{
			{
				Op: &protocol.Condition_Restrict{
					Restrict: &protocol.Condition_AttributeRestriction{
						Attribute: "a",
						Values:    []string{"1", "2"},
					},
				},
			},
			{
				Op: &protocol.Condition_Restrict{
					Restrict: &protocol.Condition_AttributeRestriction{
						Attribute: "a",
						Values:    []string{"3", "4"},
					},
				},
			},
			{
				Op: &protocol.Condition_Restrict{
					Restrict: &protocol.Condition_AttributeRestriction{
						Attribute: "b",
						Values:    []string{"1", "2"},
					},
				},
			},
		})

		So(cs.indexes([]*realmsconf.Condition{r1}), ShouldResemble, []uint32{2})
	})
}
