// Copyright 2022 The LUCI Authors.
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//      http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package listener

import (
	"context"
	"strconv"
	"strings"

	"cloud.google.com/go/pubsub"
	"google.golang.org/protobuf/encoding/protojson"

	"go.chromium.org/luci/common/logging"
	gerritpb "go.chromium.org/luci/common/proto/gerrit"

	"go.chromium.org/luci/cv/internal/changelist"
	listenerpb "go.chromium.org/luci/cv/settings/listener"
)

// gerritProcessor implements processor interface for Gerrit subscription.
type gerritProcessor struct {
	sch       scheduler
	host      string
	prjFinder *projectFinder
}

// process processes a given Gerrit pubsub message and schedules UpdateCLTask(s)
// for all the LUCI projects watching the Gerrit repo.
func (p *gerritProcessor) process(ctx context.Context, m *pubsub.Message) {
	msg := &gerritpb.SourceRepoEvent{}
	if err := protojson.Unmarshal(m.Data, msg); err != nil {
		logging.Errorf(ctx, "gerritProcessor.process: json.Unmarshal: %s", err)
		m.Nack()
		return
	}

	var repo string
	switch chunks := strings.SplitN(msg.Name, "/", 4); {
	case len(chunks) != 4, chunks[0] != "projects", chunks[2] != "repos":
		// This is the format of Gerrit pubsub payload. If the format unmatches,
		// it's likely a bug in CV or Gerrit. Nack it with an error, so that
		// troopers will find and fix the bug.
		logging.Errorf(ctx, "gerritProcessor.process: invalid repo name %q", msg.Name)
		m.Nack()
		return
	default:
		repo = chunks[3]
	}

	// MetaRevIDs by ExternalIDs.
	var eids map[string]string
	if e := msg.GetRefUpdateEvent(); e != nil {
		eids = make(map[string]string, len(e.GetRefUpdates()))
		for ref, ev := range e.GetRefUpdates() {
			// CV is only interested in CL update events, of which ref name
			// ends with "/meta" in the following format.
			// : "refs/changes/<val>/<change_num>/meta"
			chunks := strings.SplitN(ref, "/", 5)
			switch {
			case len(chunks) != 5,
				chunks[0] != "refs",
				chunks[1] != "changes",
				chunks[4] != "meta":
				continue
			}
			change, err := strconv.ParseInt(chunks[3], 10, 63)
			if err != nil {
				// This is very suspicious. Like a bug either in Gerrit or CV.
				logging.Errorf(ctx, "gerritProcessor.process: invalid change num in %q", msg)
				m.Ack()
			}
			eid, _ := changelist.GobID(p.host, change)
			eids[string(eid)] = ev.NewId
		}
	}
	if len(eids) == 0 {
		m.Ack()
		return
	}

	// applicable LUCI project(s)
	prjs, err := p.prjFinder.lookup(ctx, p.host, repo)
	if err != nil {
		logging.Errorf(ctx, "gerritProcessor.process: projectFinder.lookup: %s", err)
		m.Nack()
		return
	}
	if len(prjs) == 0 {
		m.Ack()
		return
	}
	for eid, meta := range eids {
		for _, prj := range prjs {
			task := &changelist.UpdateCLTask{
				LuciProject: prj,
				ExternalId:  eid,
				Requester:   changelist.UpdateCLTask_PUBSUB_POLL,
				Hint:        &changelist.UpdateCLTask_Hint{MetaRevId: meta},
			}
			if err := p.sch.Schedule(ctx, task); err != nil {
				m.Nack()
				logging.Errorf(ctx, "gerritProcessor.process: Schedule(%s, %s): %s", prj, eid, err)
				return
			}
		}
	}
	m.Ack()
}

func newGerritSubscriber(c *pubsub.Client, sch scheduler, prjFinder *projectFinder, settings *listenerpb.Settings_GerritSubscription) *subscriber {
	subID := settings.GetSubscriptionId()
	if subID == "" {
		subID = settings.GetHost()
	}
	sber := &subscriber{
		sub: c.Subscription(subID),
		proc: &gerritProcessor{
			sch:       sch,
			host:      settings.GetHost(),
			prjFinder: prjFinder,
		},
	}
	sber.sub.ReceiveSettings.NumGoroutines = defaultNumGoroutines
	sber.sub.ReceiveSettings.MaxOutstandingMessages = defaultMaxOutstandingMessages
	if val := settings.GetReceiveSettings().GetNumGoroutines(); val != 0 {
		sber.sub.ReceiveSettings.NumGoroutines = int(val)
	}
	if val := settings.GetReceiveSettings().GetMaxOutstandingMessages(); val != 0 {
		sber.sub.ReceiveSettings.MaxOutstandingMessages = int(val)
	}
	return sber
}

// sameGerritSubscriberSettings returns true if a given GerritSubscriber is
// configured with given settings.
func sameGerritSubscriberSettings(sber *subscriber, settings *listenerpb.Settings_GerritSubscription) bool {
	subID := settings.GetSubscriptionId()
	if subID == "" {
		subID = settings.GetHost()
	}
	return (sber.proc.(*gerritProcessor).host == settings.GetHost() &&
		sber.sub.ID() == subID &&
		sber.sameReceiveSettings(settings.GetReceiveSettings()))
}
