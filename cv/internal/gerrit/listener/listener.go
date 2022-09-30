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
	"time"

	"cloud.google.com/go/pubsub"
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
	gerritSubscribers map[string]*subscriber
	sch               scheduler
	cli               *pubsub.Client
}

// NewListener constructs a Listener.
func NewListener(cli *pubsub.Client, sch scheduler) *Listener {
	return &Listener{
		cli:               cli,
		gerritSubscribers: make(map[string]*subscriber),
		sch:               sch,
	}
}

// Run continuously evaluates the listener settings and manages workers
// for each of the subscriptions configured.
func (l *Listener) Run(ctx context.Context) {
	for {
		if err := l.reload(ctx); err != nil {
			// log the error and retry it after the interval.
			logging.Errorf(ctx, "Listener.reload: %s", err)
		}
		select {
		case <-ctx.Done():
			logging.Errorf(ctx, "Listener.Run: the context is done; exiting")
			return
		case <-time.After(reloadInterval):
		}
	}
}

// reload reloads the subscribers as configured in the settings.
//
// It will
// - start a subscriber for new subscriptions.
// - stop the subscriber for removed subscriptions.
// - restart the subscriber if the subscription settings changed.
func (l *Listener) reload(ctx context.Context) error {
	// TODO: add bb subscriber
	gcfg, err := srvcfg.GetListenerConfig(ctx)
	if err != nil {
		return errors.Reason("GetListenerConfig: %s", err).Err()
	}
	chs := l.reloadGerritSubscribers(ctx, gcfg.GetGerritSubscriptions())

	// wait until the context gets cancelled or all the worker operations are
	// completed.
	for _, ch := range chs {
		select {
		case <-ctx.Done():
			return fmt.Errorf("context cancelled before all the subscribers ops are completed")
		case <-ch:
		}
	}
	return nil
}

func (l *Listener) reloadGerritSubscribers(ctx context.Context, settings []*listenerpb.Settings_GerritSubscription) []chan struct{} {
	var chs []chan struct{}
	activeHosts := stringset.New(len(settings))
	for _, setting := range settings {
		host := setting.GetHost()
		if !activeHosts.Add(host) {
			panic(fmt.Errorf("duplicate host %q; there must be a bug in the cfg validation", host))
		}

		switch sber, ok := l.gerritSubscribers[host]; {
		case !ok:
			l.gerritSubscribers[host] = newGerritSubscriber(l.cli, l.sch, setting)
			chs = append(chs, l.gerritSubscribers[host].start(ctx))

		// If the setting changed, stop the existing subscriber and
		// start a new one.
		case !sameGerritSubscriberSettings(sber, setting):
			l.gerritSubscribers[host] = newGerritSubscriber(l.cli, l.sch, setting)
			chs = append(chs, sber.stop(ctx), l.gerritSubscribers[host].start(ctx))

		// did the subscriber stop or fail to start?
		case !sber.isStopped():
			logging.Warningf(ctx, "Subscriber for gerrit host %q was found dead; restarting", host)
			chs = append(chs, sber.start(ctx))
		}
	}

	// stop the Gerrit subscribers for the removed Gerrit hosts.
	for host, subscriber := range l.gerritSubscribers {
		if !activeHosts.Has(host) {
			logging.Infof(ctx, "Gerrit host %q was removed from the settings", host)
			chs = append(chs, subscriber.stop(ctx))
			delete(l.gerritSubscribers, host)
		}
	}
	return chs
}
