package realmsinternals

import (
	"sort"

	"go.chromium.org/luci/common/data/stringset"
	realmsconf "go.chromium.org/luci/common/proto/realms"
	"go.chromium.org/luci/server/auth/service/protocol"
	"google.golang.org/protobuf/proto"
)

// Normalizes and dedups conditions, maps them to integers.
//   Assumes all incoming realms_config_pb2.Condition are immutable and dedups
//   them by *identity* (using id(...) function), as well as by normalized values.
//   Also assumes the set of all possible *objects* ever passed to indexes(...) was
//   also passed to add_condition(...) first (so it could build id => index map).

//   This makes hot indexes(...) function fast by allowing to lookup ids instead
//   of (potentially huge) protobuf message values.

// ConditionsSet is used to normalize and dedup conditions, mapping them to integers.
type ConditionsSet struct {
	// normalized is a mapping from a serialized normalized realms_pb2.Condition
	// to a pair (normalized realms_pb2.Condition, its unique index)
	normalized map[string]*conditionMapTuple
	// indexMapping from serialized realms_config to its index.
	indexMapping map[*realmsconf.Condition]uint32

	finalized bool
}

type conditionMapTuple struct {
	cond *protocol.Condition
	idx  uint32
}

func (cs *ConditionsSet) addCond(cond *realmsconf.Condition) error {
	if _, ok := cs.indexMapping[cond]; ok {
		return nil
	}
	if cs.finalized {
		return nil
	}
	norm := &protocol.Condition{}
	var attr string

	if cond.GetRestrict() != nil {
		condValues := make([]string, len(cond.GetRestrict().GetValues()))
		copy(condValues, cond.GetRestrict().GetValues())
		condSet := stringset.NewFromSlice(condValues...)
		attr = cond.GetRestrict().GetAttribute()
		norm.Op = &protocol.Condition_Restrict{
			Restrict: &protocol.Condition_AttributeRestriction{
				Attribute: attr,
				Values:    condSet.ToSortedSlice(),
			},
		}
	}
	idx := uint32(len(cs.normalized))

	cs.normalized[conditionKey(norm)] = &conditionMapTuple{norm, idx}

	cs.indexMapping[cond] = idx
	return nil
}

func conditionKey(cond *protocol.Condition) string {
	key, err := proto.Marshal(cond)
	if err != nil {
		return ""
	}
	return string(key)
}

func sortConditions(conds []*protocol.Condition) {
	sort.Slice(conds, func(i, j int) bool {
		iAttr, jAttr := conds[i].GetRestrict().GetAttribute(), conds[j].GetRestrict().GetAttribute()
		iValsLen, jValsLen := len(conds[i].GetRestrict().GetValues()), len(conds[j].GetRestrict().GetValues())
		iVals, jVals := conds[i].GetRestrict().GetValues(), conds[j].GetRestrict().GetValues()

		if iAttr == jAttr {
			if iValsLen != jValsLen {
				return iValsLen < jValsLen
			}
			for idx, iVal := range iVals {
				return iVal < jVals[idx]
			}
		}
		return iAttr < jAttr
	})
}

func (cs *ConditionsSet) finalize() []*protocol.Condition {
	if cs.finalized {
		return nil
	}
	cs.finalized = true

	conds := []*protocol.Condition{}
	for attr := range cs.normalized {
		cond := &protocol.Condition{}
		proto.Unmarshal([]byte(attr), cond)
		conds = append(conds, cond)
	}
	sortConditions(conds)

	oldToNew := map[uint32]uint32{}

	for idx, cond := range conds {
		v, ok := cs.normalized[conditionKey(cond)]
		if !ok {
			return nil
		}
		oldToNew[v.idx] = uint32(idx)
	}

	for key, old := range cs.indexMapping {
		cs.indexMapping[key] = oldToNew[old]
	}

	return conds
}

func (cs *ConditionsSet) indexes(conds []*realmsconf.Condition) []uint32 {
	if conds == nil {
		return nil
	}
	indices := []uint32{}

	for _, cond := range conds {
		v, ok := cs.indexMapping[cond]
		if !ok {
			return nil
		}
		indices = append(indices, v)
	}
	sort.Slice(indices, func(i, j int) bool {
		return indices[i] < indices[j]
	})

	return indices
}
