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
	"fmt"
	"sync"
	"time"

	"cloud.google.com/go/pubsub"

	"go.chromium.org/luci/common/clock"
	"go.chromium.org/luci/common/data/stringset"
	"go.chromium.org/luci/common/errors"
	"go.chromium.org/luci/common/logging"

	"go.chromium.org/luci/cv/internal/changelist"
	"go.chromium.org/luci/cv/internal/configs/srvcfg"
	listenerpb "go.chromium.org/luci/cv/settings/listener"
)

const (
	// reloadInterval defines how often Listener evaluates the latest copy of
	// the subscription settings and adjusts subscribers as necessary.
	reloadInterval = time.Minute
)

// This interface encapsulate the communication with changelist.Updater.
type scheduler interface {
	Schedule(context.Context, *changelist.UpdateCLTask) error
}

// Listener fetches and process messages from the subscriptions configured
// in the settings.
type Listener struct {
	sbers map[string]*subscriber
	sch   scheduler
	cli   *pubsub.Client
}

// NewListener constructs a Listener.
func NewListener(cli *pubsub.Client, sch scheduler) *Listener {
	return &Listener{
		cli:   cli,
		sbers: make(map[string]*subscriber),
		sch:   sch,
	}
}

// Run continuously evaluates the listener settings and manages workers
// for each of the subscriptions configured.
func (l *Listener) Run(ctx context.Context) {
	for {
		gcfg, err := srvcfg.GetListenerConfig(ctx)
		if err != nil {
			// log the error and retry it after the interval.
			logging.Errorf(ctx, "GetListenerConfig: %s", err)
		} else if err := l.reload(ctx, gcfg.GetGerritSubscriptions()); err != nil {
			logging.Errorf(ctx, "Listener.reload: %s", err.Error())
		}

		select {
		case <-ctx.Done():
			logging.Errorf(ctx, "Listener.Run: the context is done; exiting")
			return
		case <-clock.After(ctx, reloadInterval):
		}
	}
}

// reload reloads the subscribers as configured in the settings.
//
// It will
// - start a subscriber for new subscriptions.
// - stop the subscriber for removed subscriptions.
// - restart the subscriber if the subscription settings changed.
func (l *Listener) reload(ctx context.Context, settings []*listenerpb.Settings_GerritSubscription) error {
	var wg sync.WaitGroup
	var mu sync.Mutex
	activeHosts := stringset.New(len(settings))
	startErrs := errors.NewLazyMultiError(len(settings))

	for i, setting := range settings {
		i, setting := i, setting
		host := setting.GetHost()
		if !activeHosts.Add(host) {
			panic(fmt.Errorf("duplicate host %q; there must be a bug in the cfg validation", host))
		}

		mu.Lock()
		sber, ok := l.sbers[host]
		mu.Unlock()
		switch {
		case !ok:
			sber = newGerritSubscriber(l.cli, l.sch, setting)
			if err := sber.start(ctx); err != nil {
				startErrs.Assign(i, err)
			}
			mu.Lock()
			l.sbers[host] = sber
			mu.Unlock()

		// If the setting changed, stop the existing subscriber and
		// start a new one.
		case !sameGerritSubscriberSettings(sber, setting):
			wg.Add(1)
			go func() {
				defer wg.Done()
				sber.stop(ctx)
				newSber := newGerritSubscriber(l.cli, l.sch, setting)
				if err := newSber.start(ctx); err != nil {
					startErrs.Assign(i, err)
				}
				mu.Lock()
				l.sbers[host] = newSber
				mu.Unlock()
			}()

		// did the subscriber stop or fail to start?
		case sber.isStopped():
			logging.Warningf(ctx, "Subscriber for gerrit host %q was found dead; restarting", host)
			if err := sber.start(ctx); err != nil {
				startErrs.Assign(i, err)
			}
		}
	}

	// stop the Gerrit subscribers for the removed Gerrit hosts.
	mu.Lock()
	for host, sber := range l.sbers {
		sber := sber
		if !activeHosts.Has(host) {
			logging.Infof(ctx, "Gerrit host %q was removed from the settings", host)
			delete(l.sbers, host)

			wg.Add(1)
			go func() {
				defer wg.Done()
				sber.stop(ctx)
			}()
		}
	}
	mu.Unlock()
	wg.Wait()
	return startErrs.Get()
}
