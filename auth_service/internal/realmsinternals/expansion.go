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
	indexMapping map[string]uint32
	// contains mappings from key to key
	// 	realms_config key -> protocol key
	//	protocol key -> realms_config key
	serializedKeysMap map[string]string

	finalized bool
}

type conditionMapTuple struct {
	cond *protocol.Condition
	idx  uint32
}

func (cs *ConditionsSet) addCond(cond *realmsconf.Condition) error {
	if _, ok := cs.indexMapping[cond.String()]; ok {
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
	cs.serializedKeysMap[configConditionKey(cond)] = conditionKey(norm)
	cs.serializedKeysMap[conditionKey(norm)] = configConditionKey(cond)
	cs.indexMapping[configConditionKey(cond)] = idx
	return nil
}

func conditionKey(cond *protocol.Condition) string {
	key, err := proto.Marshal(cond)
	if err != nil {
		return ""
	}
	return string(key)
}

func configConditionKey(cond *realmsconf.Condition) string {
	key, err := proto.Marshal(cond)
	if err != nil {
		return ""
	}
	return string(key)
}

func (cs *ConditionsSet) finalize() []*protocol.Condition {
	// sort by key
	attrSlice := []*protocol.Condition{}
	for attr := range cs.normalized {
		cond := &protocol.Condition{}
		proto.Unmarshal([]byte(attr), cond)
		attrSlice = append(attrSlice, cond)
	}

	sort.Slice(attrSlice, func(i, j int) bool {
		if attrSlice[i].GetRestrict().GetAttribute() == attrSlice[j].GetRestrict().GetAttribute() {
			if len(attrSlice[i].GetRestrict().GetValues()) != len(attrSlice[j].GetRestrict().GetValues()) {
				return len(attrSlice[i].GetRestrict().GetValues()) < len(attrSlice[j].GetRestrict().GetValues())
			}
			for idx, value := range attrSlice[i].GetRestrict().GetValues() {
				return value < attrSlice[j].GetRestrict().GetValues()[idx]
			}
		}
		return attrSlice[i].GetRestrict().GetAttribute() < attrSlice[j].GetRestrict().GetAttribute()
	})

	conds := []*protocol.Condition{}

	for idx, attrKey := range attrSlice {
		v, ok := cs.normalized[conditionKey(attrKey)]
		if !ok {
			// shouldnt happen
			return nil
		}
		v.idx = uint32(idx)
		cs.indexMapping[cs.serializedKeysMap[conditionKey(attrKey)]] = uint32(idx)
		conds = append(conds, v.cond)
	}

	return conds
}

func (cs *ConditionsSet) indexes(conds []*realmsconf.Condition) []uint32 {
	if conds == nil {
		return nil
	}
	indices := []uint32{}

	for _, cond := range conds {
		key := cs.serializedKeysMap[configConditionKey(cond)]
		v, ok := cs.indexMapping[key]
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
